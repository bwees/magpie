import { SvelteSet } from 'svelte/reactivity';
import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	deleteMediaFiles,
	getStorage,
	removeTitle,
	setScopeMonitored,
	setStorageKeep,
	syncWatchHistory,
	type StorageResponse,
	type StorageScope,
	type StorageTitleResponse,
	type WatchSyncResponse
} from '$lib/sdk';
import { showUndoToast, type UndoNotifier } from '$lib/components/undo-toast';
import { CatalogEvent } from '$lib/catalog/library-titles';
import { LibraryEvent } from '$lib/library/library';
import type { Notifier } from '$lib/library/imports-manager.svelte';
import { coalesce } from '$lib/live/coalesce';
import type { LiveConnection } from '$lib/live/live-connection';
import { LoadStatus } from '$lib/load-status';
import { formatSize } from '$lib/format';
import {
	COLLAPSED_SECTIONS,
	DeleteMode,
	isSeries,
	scopeOf,
	sectionsFor,
	suggestionSummary,
	sumBytes,
	unitsOf,
	type StorageRow,
	type StorageSection,
	type StorageSectionView,
	type StorageUnit,
	type SuggestionSummary
} from './storage';

export interface StorageApi {
	load: () => Promise<StorageResponse>;
	sync: () => Promise<WatchSyncResponse>;
	keep: (scope: StorageScope, kept: boolean) => Promise<unknown>;
	deleteFiles: (files: string[]) => Promise<unknown>;
	unmonitor: (scope: StorageScope) => Promise<unknown>;
	removeTitle: (title: string) => Promise<unknown>;
}

const sdkApi: StorageApi = {
	load: () => getStorage(),
	sync: () => syncWatchHistory(),
	keep: (scope, kept) => setStorageKeep({ scope, kept }),
	deleteFiles: (files) => deleteMediaFiles({ files }),
	unmonitor: (scope) => setScopeMonitored({ scope, monitored: false }),
	removeTitle: (title) => removeTitle(title)
};

export type StorageLive = Pick<LiveConnection, 'on' | 'onReset'>;

export const KEPT_MESSAGE = 'Kept · moved to Kept';

/** How often the page re-reads while a watch sync runs. */
export const SYNC_POLL_MS = 2_000;

/** Whether a checkbox covers all, some or none of its units. */
export enum Selection {
	ALL = 'ALL',
	SOME = 'SOME',
	NONE = 'NONE'
}

/** The selected units of one title. */
export interface SelectedTitle {
	title: StorageTitleResponse;
	units: StorageUnit[];
}

/** State and actions behind the storage page. */
export class StorageManager {
	overview = $state<StorageResponse>();
	status = $state(LoadStatus.LOADING);
	error = $state('');
	/** Epoch milliseconds of the last load, the "now" ages are shown against. */
	loadedAt = $state(Date.now());
	query = $state('');
	syncError = $state('');
	confirming = $state(false);
	deleting = $state(false);
	deleteMode = $state(DeleteMode.STOP_MONITORING);
	/** The admin's explicit choice to also stop the selected series' other and later seasons. */
	stopWholeSeries = $state(false);
	readonly collapsed = new SvelteSet<StorageSection>(COLLAPSED_SECTIONS);
	readonly expanded = new SvelteSet<string>();
	readonly selected = new SvelteSet<string>();
	readonly keeping = new SvelteSet<string>();

	readonly sections: StorageSectionView[] = $derived(
		sectionsFor(this.overview?.titles ?? [], this.query)
	);
	readonly summary: SuggestionSummary = $derived(suggestionSummary(this.overview?.titles ?? []));
	readonly #units: Record<string, StorageUnit> = $derived(
		Object.fromEntries(
			(this.overview?.titles ?? []).flatMap(unitsOf).map((unit) => [unit.key, unit])
		)
	);
	readonly selectedUnits: StorageUnit[] = $derived(
		[...this.selected].flatMap((key) => this.#units[key] ?? [])
	);
	/** Selected units that the filter or a closed section hides from the table. */
	readonly hiddenUnits: StorageUnit[] = $derived.by(() => {
		const shown = this.sections
			.filter((view) => !this.collapsed.has(view.section))
			.flatMap((view) => view.units.map((unit) => unit.key));
		return this.selectedUnits.filter((unit) => !shown.includes(unit.key));
	});
	readonly selectedBytes: number = $derived(sumBytes(this.selectedUnits));
	readonly selectedTitles: SelectedTitle[] = $derived(groupByTitle(this.selectedUnits));
	/** Remove titles is offered only when every selected title is selected whole. */
	readonly wholeTitlesSelected: boolean = $derived(
		this.selectedTitles.length > 0 &&
			this.selectedTitles.every(({ title, units }) => units.length === unitsOf(title).length)
	);
	readonly syncing: boolean = $derived(this.overview?.sync.running ?? false);

	/** The selection holds a series, so the dialog offers the whole-series choice. */
	readonly seriesSelected: boolean = $derived(
		this.selectedTitles.some(({ title }) => isSeries(title))
	);

	readonly #api: StorageApi;
	readonly #notify: Notifier;
	readonly #undo: UndoNotifier;
	readonly #reload = coalesce(() => this.load());
	#poll: ReturnType<typeof setTimeout> | undefined;

	constructor(
		api: StorageApi = sdkApi,
		notify: Notifier = toast,
		undo: UndoNotifier = showUndoToast
	) {
		this.#api = api;
		this.#notify = notify;
		this.#undo = undo;
	}

	async load(): Promise<void> {
		try {
			this.overview = await this.#api.load();
			this.loadedAt = Date.now();
			this.status = LoadStatus.READY;
			this.error = '';
			this.#pruneSelection();
		} catch (error) {
			if (this.status !== LoadStatus.READY) this.status = LoadStatus.ERROR;
			this.error = apiErrorMessage(error, 'Could not load storage.');
		}
		this.#pollWhileSyncing();
	}

	/** Returns a cleanup. */
	watch(live: StorageLive): () => void {
		const reload = () => void this.#reload();
		const stops = [
			live.on(LibraryEvent.FILE_DELETED, reload),
			live.on(LibraryEvent.FILE_IMPORTED, reload),
			live.on(LibraryEvent.FILE_TRANSCODED, reload),
			live.on(CatalogEvent.TITLE_REMOVED, reload),
			live.onReset(reload),
			() => clearTimeout(this.#poll)
		];
		return () => stops.forEach((stop) => stop());
	}

	async sync(): Promise<void> {
		if (!this.overview) return;
		try {
			this.overview.sync = await this.#api.sync();
			this.syncError = '';
		} catch (error) {
			this.syncError = apiErrorMessage(error, 'Could not start a sync.');
		}
		this.#pollWhileSyncing();
	}

	#pollWhileSyncing(): void {
		clearTimeout(this.#poll);
		if (this.syncing) this.#poll = setTimeout(() => void this.load(), SYNC_POLL_MS);
	}

	toggleSection(section: StorageSection): void {
		toggle(this.collapsed, section);
	}

	toggleRow(row: StorageRow): void {
		toggle(this.expanded, row.key);
	}

	selectionOf(units: StorageUnit[]): Selection {
		const chosen = units.filter((unit) => this.selected.has(unit.key)).length;
		if (chosen === 0) return Selection.NONE;
		return chosen === units.length ? Selection.ALL : Selection.SOME;
	}

	/** Selects the units, or clears them when all are selected already. */
	toggleSelection(units: StorageUnit[]): void {
		const select = this.selectionOf(units) !== Selection.ALL;
		for (const unit of units) {
			if (select) this.selected.add(unit.key);
			else this.selected.delete(unit.key);
		}
	}

	clearSelection(): void {
		this.selected.clear();
	}

	/** Hides only these units from the suggestions, then offers Undo. */
	async keep(units: StorageUnit[]): Promise<void> {
		const title = units[0]?.title;
		if (!title) return;
		const scope = scopeOf(title, units);
		if (!(await this.#setKept(units, scope, true))) return;
		this.#undo(KEPT_MESSAGE, () => void this.#setKept(units, scope, false));
	}

	/**
	 * Shows the units in the suggestions again. All seasons of a series kept whole show the whole series
	 * again, with the seasons it gets later. Other seasons of the series stay kept.
	 */
	async showAgain(units: StorageUnit[]): Promise<void> {
		const title = units[0]?.title;
		if (!title) return;
		const whole = title.totals.kept && units.length === unitsOf(title).length;
		await this.#setKept(units, scopeOf(title, units, whole), false);
	}

	/** Returns false when the change failed. */
	async #setKept(units: StorageUnit[], scope: StorageScope, kept: boolean): Promise<boolean> {
		for (const unit of units) this.keeping.add(unit.key);
		let done = true;
		try {
			await this.#api.keep(scope, kept);
		} catch (error) {
			done = false;
			this.#notify.error(apiErrorMessage(error, 'Could not change what is kept.'));
		} finally {
			for (const unit of units) this.keeping.delete(unit.key);
		}
		await this.load();
		return done;
	}

	askDelete(): void {
		if (this.selectedUnits.length === 0) return;
		this.deleteMode = DeleteMode.STOP_MONITORING;
		this.stopWholeSeries = false;
		this.confirming = true;
	}

	cancelDelete(): void {
		this.confirming = false;
	}

	async confirmDelete(): Promise<void> {
		const titles = this.selectedTitles;
		const bytes = this.selectedBytes;
		const mode = this.wholeTitlesSelected ? this.deleteMode : DeleteMode.STOP_MONITORING;
		this.deleting = true;
		try {
			for (const selected of titles) await this.#delete(selected, mode);
			this.#notify.success(deletedMessage(mode, bytes, titles.length));
			this.selected.clear();
		} catch (error) {
			this.#notify.error(apiErrorMessage(error, 'Could not delete everything selected.'));
		} finally {
			this.deleting = false;
			this.confirming = false;
		}
		await this.load();
	}

	async #delete({ title, units }: SelectedTitle, mode: DeleteMode): Promise<void> {
		if (mode === DeleteMode.REMOVE_TITLES) {
			await this.#api.removeTitle(title.title);
			return;
		}
		await this.#api.unmonitor(scopeOf(title, units, this.stopWholeSeries));
		await this.#api.deleteFiles(units.flatMap((unit) => unit.group.files));
	}

	#pruneSelection(): void {
		for (const key of this.selected) {
			if (!(key in this.#units)) this.selected.delete(key);
		}
	}
}

/** Removing a title deletes its files in a background job, so that can't claim the space is free yet. */
export function deletedMessage(mode: DeleteMode, bytes: number, titles: number): string {
	if (mode === DeleteMode.REMOVE_TITLES) {
		return `Removing ${titles} ${titles === 1 ? 'title' : 'titles'}; ${formatSize(bytes)} of files are deleted in the background`;
	}
	return `Freed ${formatSize(bytes)}`;
}

function toggle<T>(set: SvelteSet<T>, value: T): void {
	if (set.has(value)) set.delete(value);
	else set.add(value);
}

function groupByTitle(units: StorageUnit[]): SelectedTitle[] {
	const titles = [...new Set(units.map((unit) => unit.title))];
	return titles.map((title) => ({ title, units: units.filter((unit) => unit.title === title) }));
}
