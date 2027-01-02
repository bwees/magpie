import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	importManually,
	listImports,
	removeImport,
	type ImportResponse,
	type ManualImportRequest
} from '$lib/sdk';
import { baseName, importVideos, MediaKind, STOPPED_IMPORTS } from './library';

export interface ImportsApi {
	list: () => Promise<ImportResponse[]>;
	remove: (download: string) => Promise<unknown>;
	map: (download: string, request: ManualImportRequest) => Promise<unknown>;
}

export interface Notifier {
	success: (message: string, options?: { description?: string }) => void;
	error: (message: string, options?: { description?: string }) => void;
}

const sdkApi: ImportsApi = {
	list: () => listImports(STOPPED_IMPORTS),
	remove: (download) => removeImport(download),
	map: (download, request) => importManually(download, request)
};

const NOT_STOPPED = 'This import is not stopped any more.';

/** One video's row in the mapping picker. */
export interface VideoChoice {
	path: string;
	included: boolean;
	episodes: string[];
}

/** Map files and Remove & blocklist for a stopped import that "Needs you" names by its download. */
export class ImportsManager {
	/** The import whose Remove & blocklist dialog is open. */
	confirmingRemove = $state<ImportResponse | undefined>();

	/** The import whose mapping picker is open. */
	mapping = $state<ImportResponse | undefined>();
	choices = $state<VideoChoice[]>([]);
	mappingError = $state<string | undefined>();
	submitting = $state(false);

	readonly #api: ImportsApi;
	readonly #notify: Notifier;

	constructor(api: ImportsApi = sdkApi, notify: Notifier = toast) {
		this.#api = api;
		this.#notify = notify;
	}

	get mappingMovie(): boolean {
		return this.mapping?.kind === MediaKind.MOVIE;
	}

	/** Opens the mapping picker of a download's import. */
	async mapFiles(download: string): Promise<void> {
		const imp = await this.#find(download);
		if (imp) this.openMapping(imp);
	}

	/** Opens the confirm for Remove & blocklist. */
	async askRemove(download: string): Promise<void> {
		this.confirmingRemove = await this.#find(download);
	}

	async #find(download: string): Promise<ImportResponse | undefined> {
		try {
			const imp = (await this.#api.list()).find((row) => row.download === download);
			if (!imp) this.#notify.error(NOT_STOPPED);
			return imp;
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not load the import.'));
			return undefined;
		}
	}

	cancelRemove(): void {
		this.confirmingRemove = undefined;
	}

	/** Remove & blocklist: Magpie blocklists the release, deletes the download and looks for another. */
	async confirmRemove(): Promise<void> {
		const imp = this.confirmingRemove;
		if (!imp) {
			return;
		}
		this.confirmingRemove = undefined;
		const description = imp.releaseName;
		try {
			await this.#api.remove(imp.download);
			this.#notify.success('Import removed and blocklisted', { description });
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not remove the import.'), { description });
		}
	}

	openMapping(imp: ImportResponse): void {
		this.mapping = imp;
		this.mappingError = undefined;
		const videos = importVideos(imp);
		const movie = imp.kind === MediaKind.MOVIE;
		const firstPlayable = videos.find((v) => !v.sample) ?? videos[0];
		this.choices = videos.map((v) => ({
			path: v.path,
			included: movie ? v === firstPlayable : v.episodes.length > 0 || !v.sample,
			episodes: v.episodes.map((e) => e.episode)
		}));
	}

	closeMapping(): void {
		this.mapping = undefined;
	}

	/** A movie takes one video, so choosing one clears the others; a series takes any. */
	toggleVideo(path: string, on: boolean): void {
		for (const choice of this.choices) {
			if (choice.path === path) {
				choice.included = on || this.mappingMovie;
			} else if (this.mappingMovie) {
				choice.included = false;
			}
		}
	}

	/** Why the mapping can't be sent yet, or undefined. */
	get mappingProblem(): string | undefined {
		const included = this.choices.filter((c) => c.included);
		if (included.length === 0) {
			return 'Pick at least one video to import';
		}
		if (!this.mappingMovie) {
			const missing = included.find((c) => c.episodes.length === 0);
			if (missing) {
				return `Pick the episodes of ${baseName(missing.path)}`;
			}
			const episodes = included.flatMap((c) => c.episodes);
			if (episodes.some((e, i) => episodes.indexOf(e) !== i)) {
				return 'Two videos can’t be the same episode';
			}
		}
		return undefined;
	}

	async submitMapping(): Promise<void> {
		const imp = this.mapping;
		this.mappingError = this.mappingProblem;
		if (!imp || this.mappingError) {
			return;
		}
		const request: ManualImportRequest = {
			files: this.choices
				.filter((c) => c.included)
				.map((c) => ({ path: c.path, episodes: this.mappingMovie ? [] : c.episodes }))
		};
		this.submitting = true;
		try {
			await this.#api.map(imp.download, request);
			this.mapping = undefined;
			this.#notify.success('Import queued with your mapping', { description: imp.releaseName });
		} catch (error) {
			this.mappingError = apiErrorMessage(error, 'Could not import with this mapping.');
		} finally {
			this.submitting = false;
		}
	}
}
