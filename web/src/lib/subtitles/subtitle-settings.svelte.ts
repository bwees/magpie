import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	getSubtitleQuota,
	getSubtitleSettings,
	setSubtitleSettings,
	type QuotaResponse,
	type SubtitleSettingsBody
} from '$lib/sdk';
import { LoadStatus } from '$lib/load-status';
import { countChanges, type UnsavedSection } from '$lib/settings/form/settings-form.svelte';
import { settingsDraft, settingsError, settingsRequest, type SettingsDraft } from './subtitles';

export interface SubtitleSettingsApi {
	get: () => Promise<SubtitleSettingsBody>;
	set: (body: SubtitleSettingsBody) => Promise<SubtitleSettingsBody>;
	quota: () => Promise<QuotaResponse>;
}

export interface Notifier {
	success: (message: string) => void;
	error: (message: string) => void;
}

const sdkApi: SubtitleSettingsApi = {
	get: () => getSubtitleSettings(),
	set: (body) => setSubtitleSettings(body),
	quota: () => getSubtitleQuota()
};

/** State behind Settings → Languages & subtitles: the Subtitles-owned settings and the OpenSubtitles quota badge. */
export class SubtitleSettings implements UnsavedSection {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	saved = $state<SubtitleSettingsBody>();
	draft = $state<SettingsDraft>();
	draftError = $state<string>();
	saving = $state(false);
	quota = $state<QuotaResponse>();

	readonly #api: SubtitleSettingsApi;
	readonly #notify: Notifier;

	constructor(api: SubtitleSettingsApi = sdkApi, notify: Notifier = toast) {
		this.#api = api;
		this.#notify = notify;
	}

	get dirtyCount(): number {
		if (this.saved === undefined || this.draft === undefined) return 0;
		return countChanges(this.draft, settingsDraft(this.saved));
	}

	get dirty(): boolean {
		return this.dirtyCount > 0;
	}

	async load(): Promise<void> {
		try {
			const [saved, quota] = await Promise.all([this.#api.get(), this.#api.quota()]);
			this.#apply(saved);
			this.quota = quota;
			this.status = LoadStatus.READY;
			this.error = '';
		} catch (error) {
			this.status = LoadStatus.ERROR;
			this.error = apiErrorMessage(error, 'Could not load the subtitle settings.');
		}
	}

	discard(): void {
		if (this.saved) this.#apply(this.saved);
	}

	/** Returns false and keeps the edits when a value is out of range or the server rejects it. */
	async save(): Promise<boolean> {
		if (!this.draft) {
			return false;
		}
		this.draftError = settingsError(this.draft);
		if (this.draftError) {
			return false;
		}
		this.saving = true;
		try {
			this.#apply(await this.#api.set(settingsRequest(this.draft)));
			this.#notify.success('Subtitle settings saved');
			return true;
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not save the subtitle settings.'));
			return false;
		} finally {
			this.saving = false;
		}
	}

	#apply(saved: SubtitleSettingsBody): void {
		this.saved = saved;
		this.draft = settingsDraft(saved);
		this.draftError = undefined;
	}
}
