import {
	apiErrorMessage,
	getAcquisitionSettings,
	updateAcquisitionSettings,
	type AcquisitionSettingsResponse
} from '$lib/sdk';
import { LoadStatus } from '$lib/load-status';
import { countChanges, type UnsavedSection } from '$lib/settings/form/settings-form.svelte';

/** Ranges from 12-settings › Automatic search; the server checks the same ones. */
export const LIMITS = {
	DELAY_MINUTES: { MIN: 0, MAX: 1440 },
	SETTLE_SECONDS: { MIN: 5, MAX: 120 }
} as const;

/** Svelte binds an empty number input to null. */
interface GrabTiming {
	defaultDelayMinutes: number | null;
	settleWindowSeconds: number | null;
}

function outside(value: number | null, range: { MIN: number; MAX: number }): boolean {
	return value === null || value < range.MIN || value > range.MAX;
}

function timingError(draft: GrabTiming): string | undefined {
	if (outside(draft.defaultDelayMinutes, LIMITS.DELAY_MINUTES)) {
		return `The wait for a better release must be ${LIMITS.DELAY_MINUTES.MIN}–${LIMITS.DELAY_MINUTES.MAX} minutes`;
	}
	if (outside(draft.settleWindowSeconds, LIMITS.SETTLE_SECONDS)) {
		return `The wait for slow indexers must be ${LIMITS.SETTLE_SECONDS.MIN}–${LIMITS.SETTLE_SECONDS.MAX} seconds`;
	}
	return undefined;
}

/** How long an automatic grab waits. The server stores it with the quality settings, which a save reads again and keeps. */
export class GrabTimingManager implements UnsavedSection {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	draft = $state<GrabTiming>({ defaultDelayMinutes: null, settleWindowSeconds: null });
	draftError = $state<string>();
	saving = $state(false);
	#saved = $state<AcquisitionSettingsResponse>();

	async load(): Promise<void> {
		try {
			this.#apply(await getAcquisitionSettings());
			this.status = LoadStatus.READY;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load the wait times.');
			this.status = LoadStatus.ERROR;
		}
	}

	get dirtyCount(): number {
		return this.#saved ? countChanges({ ...this.#saved, ...this.draft }, this.#saved) : 0;
	}

	discard(): void {
		if (this.#saved) this.#apply(this.#saved);
	}

	async save(): Promise<boolean> {
		this.draftError = timingError(this.draft);
		if (this.draftError || !this.#saved) return false;
		this.saving = true;
		try {
			this.#apply(
				await updateAcquisitionSettings({
					...(await getAcquisitionSettings()),
					defaultDelayMinutes: this.draft.defaultDelayMinutes!,
					settleWindowSeconds: this.draft.settleWindowSeconds!
				})
			);
			return true;
		} catch (error) {
			this.draftError = apiErrorMessage(error, 'Could not save.');
			return false;
		} finally {
			this.saving = false;
		}
	}

	#apply(saved: AcquisitionSettingsResponse): void {
		this.#saved = saved;
		this.draft = {
			defaultDelayMinutes: saved.defaultDelayMinutes,
			settleWindowSeconds: saved.settleWindowSeconds
		};
		this.draftError = undefined;
	}
}
