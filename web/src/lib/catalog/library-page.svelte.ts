import type {
	MediaFileResponse,
	PipelineRowResponse,
	TitleCoverageResponse,
	TitleResponse
} from '$lib/sdk';
import { LiveEventType, Projection, type LiveEvents } from '$lib/activity/activity-source';
import { SDK_FEEDS, type ActivityFeeds } from '$lib/activity/feeds';
import { StatusStage } from '$lib/components/status';
import { DataBlock } from '$lib/data-block.svelte';
import { LibraryEvent } from '$lib/library/library';
import {
	SDK_LIBRARY_FEEDS,
	byTitle,
	missingOf,
	type LibraryFeeds
} from '$lib/library/library-feeds';
import { movieStatus, seriesStatus, type PosterStatus } from './library-status';
import { LibraryKind, LibrarySort, type LibraryQuery } from './library-query';
import { CATALOG_EVENTS, SDK_TITLE_LISTER, type TitleLister } from './library-titles';
import { qualityOf } from './title-facts';
import { MediaKind } from './title-page.svelte';

/** One movie or series with what Activity and Library know about it. */
export interface LibraryEntry {
	title: TitleResponse;
	/** None until the data that it needs is in. */
	status?: PosterStatus;
	/** A movie's quality and its status until it is available. A series' episodes: "11/13 episodes". */
	facts: string;
	sizeBytes: number;
	/** Failed, or without a file for something wanted and released. Not when it downloads now. */
	missing: boolean;
	/** The date of a wanted title's next episode or home release. */
	next?: string;
}

/** A letter of the index, "#" for a name that starts with no letter, and its first title. */
export interface LibraryLetter {
	letter: string;
	titleId: string;
}

type ByTitle<T> = Record<string, T>;

const COLLATOR = new Intl.Collator('en', { sensitivity: 'base', numeric: true });
/** A shorter list shows without letters. */
export const INDEXED_TITLES = 40;
const LEADING_ARTICLE = /^(the|an?)\s+/i;
const ACCENTS = /\p{Diacritic}/gu;
const LETTER = /^[a-z]/;
const OTHER_LETTER = '#';

const ACQUIRING: StatusStage[] = [StatusStage.DOWNLOADING, StatusStage.IMPORTING];

const FACT_SEPARATOR = ' · ';

function isKind(title: TitleResponse, kind: LibraryKind): boolean {
	return kind === LibraryKind.ALL || title.kind === kind.valueOf();
}

function plain(text: string): string {
	return text.normalize('NFD').replace(ACCENTS, '').toLowerCase();
}

function sortName(title: TitleResponse): string {
	return plain(title.name).replace(LEADING_ARTICLE, '');
}

function letterOf(title: TitleResponse): string {
	const [letter] = sortName(title).match(LETTER) ?? [OTHER_LETTER];
	return letter.toUpperCase();
}

const byName = (a: LibraryEntry, b: LibraryEntry) =>
	COLLATOR.compare(sortName(a.title), sortName(b.title));

const COMPARE: Record<LibrarySort, (a: LibraryEntry, b: LibraryEntry) => number> = {
	[LibrarySort.NAME]: byName,
	[LibrarySort.ADDED]: (a, b) => b.title.addedAt.localeCompare(a.title.addedAt),
	[LibrarySort.SIZE]: (a, b) => b.sizeBytes - a.sizeBytes,
	[LibrarySort.NEXT]: (a, b) => {
		if (a.next && b.next) return a.next.localeCompare(b.next);
		return Number(!a.next) - Number(!b.next) || byName(a, b);
	}
};

/** True when each word is in the name, the original name or the year. */
function matches(title: TitleResponse, words: string[]): boolean {
	const text = plain(`${title.name} ${title.originalName} ${title.year}`);
	return words.every((word) => text.includes(word));
}

function isMissing(status: PosterStatus | undefined, wanted: number): boolean {
	if (status?.stage === StatusStage.FAILED) return true;
	return wanted > 0 && !(status && ACQUIRING.includes(status.stage));
}

/** Nothing for a title that Magpie does not get: one that is not monitored, or a movie with a file. */
function nextDate(title: TitleResponse, hasFile: boolean): string | undefined {
	if (!title.monitored || (title.kind === MediaKind.MOVIE && hasFile)) return undefined;
	const { digital, physical } = title.releaseDates;
	const now = Date.now();
	return (
		[title.nextEpisode?.airDate, digital, physical].find(
			(date) => date && Date.parse(date) > now
		) ?? undefined
	);
}

/**
 * The Library: every movie and series in one grid. Catalog's titles show first. Activity's stages and
 * Library's files fill in after them.
 */
export class LibraryPage {
	kind = $state(LibraryKind.ALL);
	sort = $state(LibrarySort.NAME);
	find = $state('');
	missingOnly = $state(false);

	readonly titles: DataBlock<TitleResponse[]>;
	readonly stages: DataBlock<ByTitle<PipelineRowResponse>>;
	readonly files: DataBlock<ByTitle<MediaFileResponse[]>>;
	readonly coverage: DataBlock<ByTitle<TitleCoverageResponse>>;

	readonly #all: LibraryEntry[];
	/** The entries that match the find text, before the kind and the Missing filter. */
	readonly #found: LibraryEntry[];
	/** The found entries that the kind and the Missing filter keep, in the chosen order. */
	readonly shown: LibraryEntry[];
	/** Empty for a short list, or one that is not by name. */
	readonly letters: LibraryLetter[];
	/** How many titles of the chosen kind are missing. */
	readonly missing: number;

	readonly #feeds: ActivityFeeds;
	readonly #library: LibraryFeeds;

	constructor(
		lister: TitleLister = SDK_TITLE_LISTER,
		feeds: ActivityFeeds = SDK_FEEDS,
		library: LibraryFeeds = SDK_LIBRARY_FEEDS
	) {
		this.#feeds = feeds;
		this.#library = library;
		this.titles = new DataBlock({
			fetch: async () =>
				(await Promise.all([lister(MediaKind.MOVIE), lister(MediaKind.SERIES)])).flat(),
			initial: [],
			isEmpty: (titles) => titles.length === 0,
			failure: 'Could not load your library.'
		});
		this.stages = this.#details((ids) => this.#stagesOf(ids), MediaKind.MOVIE);
		this.files = this.#details((ids) => this.#filesOf(ids), MediaKind.MOVIE);
		this.coverage = this.#details((ids) => this.#coverageOf(ids), MediaKind.SERIES);
		this.#all = $derived(this.titles.data.map((title) => this.#entry(title)));
		this.missing = $derived(
			this.#all.filter((entry) => entry.missing && isKind(entry.title, this.kind)).length
		);
		this.#found = $derived.by(() => {
			const words = plain(this.find).split(/\s+/).filter(Boolean);
			return this.#all.filter((entry) => matches(entry.title, words));
		});
		this.shown = $derived(
			this.#found
				.filter((entry) => isKind(entry.title, this.kind) && (entry.missing || !this.missingOnly))
				.sort(COMPARE[this.sort])
		);
		this.letters = $derived.by(() => {
			if (this.sort !== LibrarySort.NAME || this.shown.length < INDEXED_TITLES) return [];
			return [...Map.groupBy(this.shown, (entry) => letterOf(entry.title))].map(
				([letter, [first]]) => ({ letter, titleId: first.title.id })
			);
		});
	}

	/** One of the blocks that fill in the titles of one kind. */
	#details<T>(fetch: (ids: string[]) => Promise<ByTitle<T>>, kind: MediaKind) {
		return new DataBlock<ByTitle<T>>({
			fetch: () =>
				fetch(this.titles.data.filter((title) => title.kind === kind).map((title) => title.id)),
			initial: {},
			isEmpty: () => false,
			failure: 'Could not load the status of your titles.'
		});
	}

	async #stagesOf(ids: string[]): Promise<ByTitle<PipelineRowResponse>> {
		return Object.fromEntries((await this.#feeds.stages(ids)).map((row) => [row.titleId, row]));
	}

	async #filesOf(ids: string[]): Promise<ByTitle<MediaFileResponse[]>> {
		return byTitle(await this.#library.files(ids), (file) => file.title);
	}

	async #coverageOf(ids: string[]): Promise<ByTitle<TitleCoverageResponse>> {
		return Object.fromEntries((await this.#library.coverage(ids)).map((row) => [row.title, row]));
	}

	#entry(title: TitleResponse): LibraryEntry {
		if (title.kind === MediaKind.SERIES) {
			const coverage = this.coverage.data[title.id];
			const status = seriesStatus(coverage);
			return {
				title,
				status,
				facts: coverage ? `${coverage.episodesWithFile}/${coverage.episodesWanted} episodes` : '',
				sizeBytes: coverage?.sizeBytes ?? 0,
				missing: isMissing(status, coverage ? missingOf(coverage) : 0),
				next: nextDate(title, false)
			};
		}
		const files = this.files.data[title.id] ?? [];
		const stage = this.stages.data[title.id];
		const known = stage !== undefined || this.files.ready;
		const status = known ? movieStatus(stage, files.length > 0) : undefined;
		return {
			title,
			status,
			facts: [
				files[0] && qualityOf(files[0]),
				status?.stage !== StatusStage.AVAILABLE && status?.label
			]
				.filter(Boolean)
				.join(FACT_SEPARATOR),
			sizeBytes: files.reduce((sum, file) => sum + file.size, 0),
			missing: isMissing(
				status,
				Number(this.files.ready && files.length === 0 && title.monitored && title.released)
			),
			next: nextDate(title, files.length > 0)
		};
	}

	/** Why titles have no status, or empty. */
	get detailsError(): string {
		return this.stages.error || this.files.error || this.coverage.error;
	}

	/** Matches that the kind or the Missing filter hides. */
	get elsewhere(): number {
		return this.#found.length - this.shown.length;
	}

	/** What Enter opens: a name that starts with the find text, or else the first match. */
	get best(): LibraryEntry | undefined {
		const text = plain(this.find.trim());
		return (
			this.shown.find(({ title }) => plain(title.name).startsWith(text)) ??
			this.shown.find(({ title }) => sortName(title).startsWith(text)) ??
			this.shown[0]
		);
	}

	get query(): LibraryQuery {
		return {
			kind: this.kind,
			sort: this.sort,
			find: this.find.trim(),
			missingOnly: this.missingOnly
		};
	}

	showAll(): void {
		this.kind = LibraryKind.ALL;
		this.missingOnly = false;
	}

	show({ kind, sort, find, missingOnly }: LibraryQuery): void {
		this.kind = kind;
		this.sort = sort;
		this.find = find;
		this.missingOnly = missingOnly;
	}

	count(kind: LibraryKind): number {
		return this.titles.data.filter((title) => isKind(title, kind)).length;
	}

	/** Loads the library, or refreshes it in place when the user comes back to it. */
	async load(): Promise<void> {
		if (this.titles.ready) return this.refresh();
		await this.titles.load();
		await this.loadDetails();
	}

	async loadDetails(): Promise<void> {
		await Promise.all([this.stages.load(), this.files.load(), this.coverage.load()]);
	}

	async refresh(): Promise<void> {
		await this.titles.refresh();
		await Promise.all([this.stages.refresh(), this.files.refresh(), this.coverage.refresh()]);
	}

	/** Reads one title's stage, files or coverage again. A failure keeps what is shown. */
	async #refreshTitle(id: string): Promise<void> {
		const title = this.titles.data.find((known) => known.id === id);
		if (!title) return;
		try {
			if (title.kind === MediaKind.SERIES) {
				this.coverage.data = { ...this.coverage.data, ...(await this.#coverageOf([id])) };
				return;
			}
			const [stages, files] = await Promise.all([this.#stagesOf([id]), this.#filesOf([id])]);
			this.stages.data = { ...this.stages.data, ...stages };
			this.files.data = { ...this.files.data, [id]: files[id] ?? [] };
		} catch {
			// The entry keeps its last status until the next update.
		}
	}

	/** Follows catalog, pipeline and file events until the returned function is called. */
	watch(live: LiveEvents): () => void {
		const stops = [
			...CATALOG_EVENTS.map((type) => live.on(type, () => void this.refresh())),
			live.on(LiveEventType.PROJECTION_UPDATED, ({ data }) => {
				if (data.projection === Projection.PIPELINE && data.title) {
					void this.#refreshTitle(data.title);
				}
			}),
			...[LibraryEvent.FILE_IMPORTED, LibraryEvent.FILE_DELETED, LibraryEvent.ITEM_AVAILABLE].map(
				(type) =>
					live.on(type, ({ data }) => {
						if ('title' in data && data.title) void this.#refreshTitle(data.title);
					})
			),
			live.onReset(() => void this.refresh())
		];
		return () => stops.forEach((stop) => stop());
	}
}
