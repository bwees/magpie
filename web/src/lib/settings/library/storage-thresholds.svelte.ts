import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	getStorageThresholds,
	setStorageThresholds,
	type StorageThresholdsRequest,
	type StorageThresholdsResponse
} from '$lib/sdk';
import { LoadStatus } from '$lib/load-status';

export interface StorageThresholdsApi {
	get: () => Promise<StorageThresholdsResponse>;
	set: (request: StorageThresholdsRequest) => Promise<StorageThresholdsResponse>;
}

export interface Notifier {
	success: (message: string) => void;
	error: (message: string) => void;
}

const sdkApi: StorageThresholdsApi = {
	get: () => getStorageThresholds(),
	set: (request) => setStorageThresholds(request)
};

export type ThresholdField = keyof StorageThresholdsRequest;

export const THRESHOLD_FIELDS: { field: ThresholdField; label: string; unit: string }[] = [
	{ field: 'neverWatchedDays', label: 'Never watched after', unit: 'days in the library' },
	{ field: 'staleDays', label: 'Not watched for', unit: 'days' },
	{ field: 'finishedSeasonDays', label: 'Finished season idle for', unit: 'days' },
	{ field: 'largeGbPerHour', label: 'Large above', unit: 'GB per hour' }
];

/** Empty inputs bind as null. */
export type ThresholdsDraft = Record<ThresholdField, number | null>;

const EMPTY_DRAFT: ThresholdsDraft = {
	neverWatchedDays: null,
	staleDays: null,
	finishedSeasonDays: null,
	largeGbPerHour: null
};

export function thresholdsError(draft: ThresholdsDraft): string | undefined {
	const values = Object.values(draft);
	if (values.some((value) => value === null || Number.isNaN(value)))
		return 'Fill in every threshold.';
	if (values.some((value) => (value ?? 0) < 0)) return 'Thresholds can’t be negative.';
	return undefined;
}

/** State behind the storage suggestions card in Settings → Library. */
export class StorageThresholdsManager {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	draft = $state<ThresholdsDraft>({ ...EMPTY_DRAFT });
	draftError = $state<string>();
	saving = $state(false);

	readonly #api: StorageThresholdsApi;
	readonly #notify: Notifier;

	constructor(api: StorageThresholdsApi = sdkApi, notify: Notifier = toast) {
		this.#api = api;
		this.#notify = notify;
	}

	async load(): Promise<void> {
		try {
			this.draft = { ...(await this.#api.get()) };
			this.status = LoadStatus.READY;
			this.error = '';
		} catch (error) {
			this.status = LoadStatus.ERROR;
			this.error = apiErrorMessage(error, 'Could not load the storage thresholds.');
		}
	}

	async save(): Promise<void> {
		this.draftError = thresholdsError(this.draft);
		if (this.draftError) return;
		this.saving = true;
		try {
			this.draft = { ...(await this.#api.set(this.draft as StorageThresholdsRequest)) };
			this.#notify.success('Storage thresholds saved');
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not save the storage thresholds.'));
		} finally {
			this.saving = false;
		}
	}
}
