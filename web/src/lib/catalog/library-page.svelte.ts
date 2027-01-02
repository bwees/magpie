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
import { episodeCode } from './episodes';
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
	/** Wanted and released items without a file: 0 or 1 for a movie, a count for a series. */
	missing: number;
}

export interface LibrarySection {
	/** "A", "#" for a name that starts with no letter, or empty when the list has no letters. */
	letter: string;
	entries: LibraryEntry[];
}

/** A title's next episode or home release. */
export interface Upcoming {
	title: TitleResponse;
	at: string;
	what: string;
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

const DIGITAL = 'Digital release';
const PHYSICAL = 'Disc release';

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
	[LibrarySort.SIZE]: (a, b) => b.sizeBytes - a.sizeBytes
};

/** A title that Magpie will get: a monitored series, or a monitored movie without a file. */
function awaits({ title, sizeBytes }: LibraryEntry): boolean {
	return title.monitored && (title.kind === MediaKind.SERIES || sizeBytes === 0);
}

/** True when each word is in the name, the original name or the year. */
function matches(title: TitleResponse, words: string[]): boolean {
	const text = plain(`${title.name} ${title.originalName} ${title.year}`);
	return words.every((word) => text.includes(word));
}

function upcomingOf(title: TitleResponse, now: number): Upcoming[] {
	const { digital, physical } = title.releaseDates;
	const next = title.nextEpisode;
	const dates = next
		? [{ at: next.airDate, what: episodeCode(next.season, next.number) }]
		: [
				{ at: digital, what: DIGITAL },
				{ at: physical, what: PHYSICAL }
			];
	return dates
		.flatMap(({ at, what }) => (at && Date.parse(at) > now ? [{ title, at, what }] : []))
		.slice(0, 1);
}

/**
 * The Library: every movie and series in one index, the titles that are not complete, and what comes
 * next. Catalog's titles show first. Activity's stages and Library's files fill in after them.
 */
export class LibraryPage {
	kind = $state(LibraryKind.ALL);
	sort = $state(LibrarySort.NAME);
	find = $state('');

	readonly titles: DataBlock<TitleResponse[]>;
	readonly stages: DataBlock<ByTitle<PipelineRowResponse>>;
	readonly files: DataBlock<ByTitle<MediaFileResponse[]>>;
	readonly coverage: DataBlock<ByTitle<TitleCoverageResponse>>;

	readonly #all: LibraryEntry[];
	/** The entries of every kind that match the find text. */
	readonly #found: LibraryEntry[];
	/** The entries of the chosen kind that match the find text, in the chosen order. */
	readonly shown: LibraryEntry[];
	readonly sections: LibrarySection[];
	/** Failed titles first, then the most missing. A title that downloads now is in Activity. */
	readonly incomplete: LibraryEntry[];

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
		const ofKind = $derived(this.#all.filter((entry) => isKind(entry.title, this.kind)));
		this.#found = $derived.by(() => {
			const words = plain(this.find).split(/\s+/).filter(Boolean);
			return this.#all.filter((entry) => matches(entry.title, words));
		});
		this.shown = $derived(
			this.#found.filter((entry) => isKind(entry.title, this.kind)).sort(COMPARE[this.sort])
		);
		this.sections = $derived.by(() => {
			if (this.sort !== LibrarySort.NAME || this.shown.length < INDEXED_TITLES)
				return [{ letter: '', entries: this.shown }];
			return [...Map.groupBy(this.shown, (entry) => letterOf(entry.title))].map(
				([letter, entries]) => ({ letter, entries })
			);
		});
		this.incomplete = $derived(
			ofKind
				.filter((entry) => entry.status?.stage === StatusStage.FAILED || entry.missing > 0)
				.filter((entry) => !entry.status || !ACQUIRING.includes(entry.status.stage))
				.sort(
					(a, b) =>
						Number(b.status?.stage === StatusStage.FAILED) -
							Number(a.status?.stage === StatusStage.FAILED) ||
						b.missing - a.missing ||
						byName(a, b)
				)
		);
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
			return {
				title,
				status: seriesStatus(coverage),
				facts: coverage ? `${coverage.episodesWithFile}/${coverage.episodesWanted} episodes` : '',
				sizeBytes: coverage?.sizeBytes ?? 0,
				missing: coverage ? missingOf(coverage) : 0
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
			missing: this.files.ready && files.length === 0 && title.monitored && title.released ? 1 : 0
		};
	}

	/** The soonest first. */
	upcoming(now = Date.now()): Upcoming[] {
		return this.#all
			.filter((entry) => isKind(entry.title, this.kind) && awaits(entry))
			.flatMap((entry) => upcomingOf(entry.title, now))
			.sort((a, b) => a.at.localeCompare(b.at));
	}

	/** Why titles have no status, or empty. */
	get detailsError(): string {
		return this.stages.error || this.files.error || this.coverage.error;
	}

	/** The shortlists lead the index only. A sort or a find text asks for one list. */
	get browsing(): boolean {
		return this.sort === LibrarySort.NAME && this.find.trim() === '';
	}

	/** Matches of the other kinds, for a kind without a match. */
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
		return { kind: this.kind, sort: this.sort, find: this.find.trim() };
	}

	show({ kind, sort, find }: LibraryQuery): void {
		this.kind = kind;
		this.sort = sort;
		this.find = find;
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
