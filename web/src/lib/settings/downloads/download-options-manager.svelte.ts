import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	getDownloadOptions,
	setDownloadOptions,
	type DownloadOptionsRequest,
	type DownloadOptionsResponse
} from '$lib/sdk';
import type { SeedingMode } from '$lib/downloads/downloads';
import { LoadStatus } from '$lib/load-status';
import {
	LIMITS,
	optionsRequest,
	patternError,
	SEEDING_MODE_LABELS,
	seedingGoalDraft,
	seedingGoalError,
	timeoutsChange,
	timeoutsDraft,
	timeoutsError,
	zeroGoalWarning,
	type SeedingGoalDraft,
	type TimeoutsDraft
} from './download-options';
import { countChanges, type UnsavedSection } from '$lib/settings/form/settings-form.svelte';

export interface DownloadOptionsApi {
	get: () => Promise<DownloadOptionsResponse>;
	set: (request: DownloadOptionsRequest) => Promise<DownloadOptionsResponse>;
}

export interface Notifier {
	success: (message: string) => void;
	error: (message: string) => void;
}

const sdkApi: DownloadOptionsApi = {
	get: () => getDownloadOptions(),
	set: (request) => setDownloadOptions(request)
};

/**
 * State behind Settings → Downloads. Patterns, the switch and the mode save at once; the goal and the
 * timeouts wait for the save bar.
 */
export class DownloadOptionsManager implements UnsavedSection {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	saved = $state<DownloadOptionsResponse>();
	timeouts = $state<TimeoutsDraft>({ metadataTimeoutMinutes: null, stalledLimitHours: null });
	timeoutsError = $state<string>();
	newPattern = $state('');
	patternError = $state<string>();
	seedingGoal = $state<SeedingGoalDraft>({ seedRatio: null, seedDays: null });
	seedingGoalError = $state<string>();
	saving = $state(false);

	readonly #api: DownloadOptionsApi;
	readonly #notify: Notifier;

	constructor(api: DownloadOptionsApi = sdkApi, notify: Notifier = toast) {
		this.#api = api;
		this.#notify = notify;
	}

	async load(): Promise<void> {
		try {
			this.#apply(await this.#api.get());
			this.status = LoadStatus.READY;
			this.error = '';
		} catch (error) {
			this.status = LoadStatus.ERROR;
			this.error = apiErrorMessage(error, 'Could not load the download settings.');
		}
	}

	async setEnabled(enabled: boolean): Promise<void> {
		await this.#save({ blockedFilesEnabled: enabled });
	}

	async addPattern(): Promise<void> {
		const pattern = this.newPattern.trim();
		this.patternError = patternError(pattern, this.saved?.blockedPatterns ?? []);
		if (this.patternError || !this.saved) {
			return;
		}
		if (await this.#save({ blockedPatterns: [...this.saved.blockedPatterns, pattern] })) {
			this.newPattern = '';
		}
	}

	async removePattern(pattern: string): Promise<void> {
		if (!this.saved) {
			return;
		}
		await this.#save({ blockedPatterns: this.saved.blockedPatterns.filter((p) => p !== pattern) });
	}

	async setSeedingMode(mode: SeedingMode): Promise<void> {
		if (await this.#save({ seedingMode: mode })) {
			this.#notify.success(`After download: ${SEEDING_MODE_LABELS[mode]}`);
		}
	}

	/** The number of goal and timeout fields that differ from the stored options. */
	get dirtyCount(): number {
		if (!this.saved) return 0;
		return (
			countChanges(this.seedingGoal, seedingGoalDraft(this.saved)) +
			countChanges(this.timeouts, timeoutsDraft(this.saved))
		);
	}

	get zeroGoalWarning(): string | undefined {
		return zeroGoalWarning(this.seedingGoal);
	}

	/** Saves the goal and timeout edits in one request, after it checks their ranges. */
	async save(): Promise<boolean> {
		this.seedingGoalError = seedingGoalError(this.seedingGoal);
		this.timeoutsError = timeoutsError(this.timeouts);
		if (this.seedingGoalError || this.timeoutsError) {
			return false;
		}
		const change = {
			seedRatio: this.seedingGoal.seedRatio ?? LIMITS.SEED_RATIO.MIN,
			seedDays: this.seedingGoal.seedDays ?? LIMITS.SEED_DAYS.MIN,
			...timeoutsChange(this.timeouts)
		};
		if (!(await this.#save(change)) || !this.saved) {
			return false;
		}
		this.#apply(this.saved);
		this.#notify.success('Download settings saved');
		return true;
	}

	discard(): void {
		if (this.saved) this.#apply(this.saved);
		this.seedingGoalError = undefined;
		this.timeoutsError = undefined;
	}

	/** Keeps unsaved timeout edits; only the stored options change. */
	async #save(change: Partial<DownloadOptionsRequest>): Promise<boolean> {
		if (!this.saved) {
			return false;
		}
		this.saving = true;
		try {
			this.saved = await this.#api.set(optionsRequest(this.saved, change));
			return true;
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not save the download settings.'));
			return false;
		} finally {
			this.saving = false;
		}
	}

	#apply(options: DownloadOptionsResponse): void {
		this.saved = options;
		this.timeouts = timeoutsDraft(options);
		this.seedingGoal = seedingGoalDraft(options);
	}
}
