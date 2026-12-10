import type {
	AgentResponse,
	AttentionItemResponse,
	BacklogResponse,
	CutoffStatusResponse,
	DiscoverDetailResponse,
	DiscoverResponse,
	DownloadResponse,
	EpisodeGroupResponse,
	EpisodeResponse,
	FileSubtitlesResponse,
	IndexerListResponse,
	IndexerOptionsResponse,
	IndexerResponse,
	IssueListResponse,
	IssueResponse,
	IssueThreadResponse,
	HistoryEntryResponse,
	JobListResponse,
	JobResponse,
	MeResponse,
	MediaFileResponse,
	NotificationKindResponse,
	NotificationListResponse,
	NotificationResponse,
	NotificationUrlResponse,
	PipelineRowResponse,
	ProfileSummaryResponse,
	Quality,
	ReleaseDecision,
	RequestListResponse,
	RequestResponse,
	SearchResponse,
	SeasonResponse,
	StorageGroupResponse,
	StorageResponse,
	StorageTitleResponse,
	TimelineEntryResponse,
	TitleAccessResponse,
	TitleCoverageResponse,
	TitleResponse,
	TitleSeasonsResponse,
	TranscodeSettingsResponse,
	WantedLanguagesResponse
} from '../../src/lib/sdk';
import {
	AttentionAction,
	AttentionCause,
	AttentionKind,
	AttentionTier
} from '../../src/lib/activity/attention';
import { Severity, Stage, SubsState, TranscodeState } from '../../src/lib/activity/pipeline';
import { StepState, stepsNotRun } from '../../src/lib/activity/steps';
import { DownloadState, SeedingMode } from '../../src/lib/downloads/downloads';
import { MediaKind, StreamKind } from '../../src/lib/library/library';
import {
	IndexerPrivacy,
	IndexerStatus,
	SeedingOverride
} from '../../src/lib/settings/indexers/indexer-settings';
import { Capability, TransferMode } from '../../src/lib/transcode/agents';
import { JobKind, JobOrigin, JobState } from '../../src/lib/transcode/gpu-jobs';
import {
	Preset,
	ResolutionClass,
	SkipReason,
	TargetCodec
} from '../../src/lib/transcode/transcode-settings';

/** The moment every screenshot is taken at, so relative times never change. */
export const NOW = '2026-10-11T12:00:00Z';

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;
const GIB = 1024 ** 3;
const MIB = 1024 ** 2;

function ago(ms: number): string {
	return new Date(Date.parse(NOW) - ms).toISOString();
}

// ---- W0 design system: detail popovers ----

/** Why the basement GPU fails its encoder checks. */
export const FAILED_CHECK_REASON = 'not supported';

/** Longer than a phone row, so only a tap shows all of it. */
export const LONG_REQUEST_REASON =
	'No release met the 1080p profile after 3 searches. The best release was 720p WEB-DL from TorrentLeech.';

// ---- end W0 design system ----

// ---- W3 library, requests and storage ----

/** The live percent of the Oppenheimer download, for the poster's bar and icon label. */
export const W3_DOWNLOAD_PERCENT = 42;

const W3_KIND_MOVIE = 'MOVIE';
const W3_KIND_SERIES = 'SERIES';
const W3_NEVER_WATCHED = 'NEVER_WATCHED';
const W3_STALE = 'STALE';
const W3_FINISHED_SEASON = 'FINISHED_SEASON';
const W3_LARGE = 'LARGE';
const W3_EPISODE_SECONDS = 3_000;
const W3_MOVIE_SECONDS = 9_000;

function w3Group(overrides: Partial<StorageGroupResponse>): StorageGroupResponse {
	return {
		season: null,
		episodes: 0,
		episodesWatched: 0,
		durationSeconds: W3_MOVIE_SECONDS,
		files: ['F-storage'],
		importedAt: ago(400 * DAY_MS),
		kept: false,
		monitored: true,
		reasons: [],
		sizeBytes: 0,
		watch: { lastPlayedAt: null, plays: 0, started: false, viewers: 0 },
		...overrides
	};
}

function w3Movie(
	title: string,
	name: string,
	year: number,
	group: Partial<StorageGroupResponse>
): StorageTitleResponse {
	const totals = w3Group(group);
	return { title, name, year, kind: W3_KIND_MOVIE, seasons: [totals], totals };
}

function w3Series(
	title: string,
	name: string,
	year: number,
	seasons: Partial<StorageGroupResponse>[]
): StorageTitleResponse {
	const groups = seasons.map((season, index) =>
		w3Group({ season: index + 1, durationSeconds: W3_EPISODE_SECONDS, ...season })
	);
	const totals = w3Group({
		sizeBytes: groups.reduce((sum, group) => sum + group.sizeBytes, 0),
		kept: groups.every((group) => group.kept)
	});
	return { title, name, year, kind: W3_KIND_SERIES, seasons: groups, totals };
}

export const STORAGE: StorageResponse = {
	disks: [
		{
			paths: ['/media/movies', '/media/tv'],
			totalBytes: 8 * 1024 * GIB,
			freeBytes: 2.1 * 1024 * GIB,
			magpieBytes: 4.6 * 1024 * GIB,
			error: ''
		}
	],
	sync: {
		running: false,
		syncedAt: ago(52 * MINUTE_MS),
		startedAt: ago(53 * MINUTE_MS),
		trusted: true,
		playedPaths: 412,
		matchedPaths: 410,
		error: ''
	},
	thresholds: { neverWatchedDays: 90, staleDays: 180, finishedSeasonDays: 60, largeGbPerHour: 10 },
	titles: [
		w3Movie('M6', 'The Holdovers', 2023, {
			sizeBytes: 62 * GIB,
			reasons: [W3_NEVER_WATCHED, W3_LARGE]
		}),
		w3Movie('M3', 'Past Lives', 2023, { sizeBytes: 28 * GIB, reasons: [W3_NEVER_WATCHED] }),
		w3Movie('M1', 'Dune: Part Two', 2024, {
			sizeBytes: 68 * GIB,
			reasons: [W3_STALE, W3_LARGE],
			watch: { lastPlayedAt: ago(240 * DAY_MS), plays: 3, started: true, viewers: 2 }
		}),
		w3Series('S3', 'Chernobyl', 2019, [
			{
				sizeBytes: 21 * GIB,
				episodes: 5,
				episodesWatched: 5,
				reasons: [W3_FINISHED_SEASON],
				watch: { lastPlayedAt: ago(120 * DAY_MS), plays: 12, started: true, viewers: 1 }
			}
		]),
		w3Series('S2', 'Slow Horses', 2022, [
			{
				sizeBytes: 24 * GIB,
				episodes: 6,
				episodesWatched: 2,
				watch: { lastPlayedAt: ago(3 * DAY_MS), plays: 4, started: true, viewers: 1 }
			}
		]),
		w3Series('S4', 'Station Eleven', 2021, [
			{ sizeBytes: 17 * GIB, episodes: 9, episodesWatched: 9, kept: true }
		])
	]
};

// ---- end W3 library, requests and storage ----

const ADMIN_ROLE = 'ADMIN';
const REQUEST_ORIGIN = 'REQUEST';
const ENGLISH = 'en';

/** Mirrors $lib/requests/requests, which loads the SDK client and so can't run outside Vite. */
enum RequestStatus {
	PENDING = 'PENDING',
	APPROVED = 'APPROVED',
	AVAILABLE = 'AVAILABLE',
	DECLINED = 'DECLINED',
	FAILED = 'FAILED'
}

enum RequestScope {
	MOVIE = 'MOVIE',
	SEASONS = 'SEASONS'
}

/** Values the Go side owns but the web app has no enum for. */
const SEARCH_INDEXER = { DONE: 'DONE', PENDING: 'PENDING', FAILED: 'FAILED' } as const;
const SEARCH_TRIGGER_INTERACTIVE = 'INTERACTIVE';
const GRAB_TRIGGER = 'AUTOMATIC';
const NOTIFICATION_KIND = 'TITLE_AVAILABLE';

export const TITLE_ACCESS: TitleAccessResponse = { manageFiles: true };

export const ME: MeResponse = {
	id: 'U1',
	displayName: 'Brandon',
	username: 'admin',
	localAdmin: true,
	setupInProgress: false,
	role: ADMIN_ROLE,
	permissions: {
		autoApproveMovies: true,
		autoApproveTv: true,
		reportIssues: true,
		viewOthersRequests: true,
		manageFiles: true
	}
};

const REQUESTERS = [
	{ id: 'U2', displayName: 'Maya Lin' },
	{ id: 'U3', displayName: 'Theo Grant' }
];

const ME_AUTHOR = { id: ME.id, displayName: ME.displayName };

/** A poster colour per title, so the generated posters look different. */
export const POSTER_COLOURS: Record<string, string> = {
	M1: '#b07a3c',
	M2: '#3c5a7a',
	M3: '#6b3c7a',
	M4: '#7a3c3c',
	M5: '#3c7a5e',
	M6: '#7a6b3c',
	S1: '#2f6f73',
	S2: '#5e4a7a',
	S3: '#7a5a3c',
	S4: '#3c4f7a'
};

function poster(id: string): string {
	return `/api/catalog/images/${id}/poster`;
}

function movie(id: string, name: string, year: number, overview = ''): TitleResponse {
	return {
		id,
		kind: MediaKind.MOVIE,
		name,
		originalName: name,
		overview,
		year,
		tmdbId: year,
		tvdbId: null,
		imdbId: null,
		addedAt: ago(DAY_MS),
		episodeGroupId: '',
		images: { poster: poster(id), backdrop: null, logo: null },
		languagesOverride: null,
		monitored: true,
		monitorFutureSeasons: false,
		allowUpgrades: false,
		origin: REQUEST_ORIGIN,
		originalLanguage: ENGLISH,
		profileId: 'P1',
		releaseDates: { theatrical: null, digital: null, physical: null },
		released: true,
		releasedAt: null,
		requestedBy: null,
		runtimeMinutes: 0,
		seasonCount: 0,
		seasons: [],
		seriesStatus: '',
		wantedEpisodeCount: 0
	};
}

const EPISODE_NAMES = [
	'Good News About Hell',
	'Half Loop',
	'In Perpetuity',
	'The You You Are',
	'The Grim Barbarity of Optics and Design',
	'Hide and Seek',
	'Defiant Jazz',
	"What's for Dinner?",
	'The We We Are'
];

function episodes(
	seriesId: string,
	season: number,
	count: number,
	released: number
): EpisodeResponse[] {
	return EPISODE_NAMES.slice(0, count).map((name, index) => ({
		id: `${seriesId}-S${season}E${index + 1}`,
		name,
		number: index + 1,
		season,
		airedNumber: index + 1,
		airedSeason: season,
		airDate: ago((count - index) * 7 * DAY_MS),
		monitored: true,
		released: index < released,
		runtimeMinutes: 55
	}));
}

function series(
	id: string,
	name: string,
	year: number,
	status: string,
	seasons: SeasonResponse[],
	overview = ''
): TitleResponse {
	const wanted = seasons.flatMap((season) => season.episodes.filter((e) => e.released)).length;
	return {
		...movie(id, name, year, overview),
		kind: MediaKind.SERIES,
		seriesStatus: status,
		seasonCount: seasons.length,
		seasons,
		wantedEpisodeCount: wanted,
		monitorFutureSeasons: true
	};
}

const CONTINUING = 'CONTINUING';
const ENDED = 'ENDED';

export const MOVIES: TitleResponse[] = [
	{
		...movie(
			'M1',
			'Dune: Part Two',
			2024,
			'Paul Atreides unites with Chani and the Fremen while on a path of revenge against the conspirators who destroyed his family. Facing a choice between the love of his life and the fate of the known universe, he endeavors to prevent a terrible future only he can foresee.'
		),
		requestedBy: 'U2'
	},
	movie('M2', 'Oppenheimer', 2023),
	movie('M3', 'Past Lives', 2023),
	movie('M4', 'Aftersun', 2022),
	movie('M5', 'Perfect Days', 2023),
	movie('M6', 'The Holdovers', 2023)
];

export const SERIES: TitleResponse[] = [
	{
		...series(
			'S1',
			'Severance',
			2022,
			CONTINUING,
			[
				{ number: 1, monitored: true, episodes: episodes('S1', 1, 9, 9) },
				{ number: 2, monitored: true, episodes: episodes('S1', 2, 6, 4) }
			],
			'Mark leads a team of office workers whose memories have been surgically divided between their work and personal lives. When a mysterious colleague appears outside of work, it begins a journey to discover the truth about their jobs.'
		),
		nextEpisode: { season: 2, number: 5, airDate: '2026-10-17' }
	},
	series('S2', 'Slow Horses', 2022, CONTINUING, [
		{ number: 1, monitored: true, episodes: episodes('S2', 1, 6, 6) }
	]),
	series('S3', 'Chernobyl', 2019, ENDED, [
		{ number: 1, monitored: true, episodes: episodes('S3', 1, 5, 5) }
	]),
	series('S4', 'Station Eleven', 2021, ENDED, [
		{ number: 1, monitored: true, episodes: episodes('S4', 1, 9, 9) }
	])
];

export const TITLES = [...MOVIES, ...SERIES];

export const MOVIE_ID = 'M1';
export const SERIES_ID = 'S1';

// --- W0 shared data model: the wanted flag, live percent and per-episode steps of pipeline rows,
// and the wanted count of coverage rows. Pages do not read these fields yet. ---

function w0PipelineFields(): Pick<
	PipelineRowResponse,
	'wanted' | 'percent' | 'requestId' | 'steps'
> {
	return { wanted: true, percent: null, requestId: null, steps: stepsNotRun() };
}

function w0WantedEpisodes(titleId: string): number {
	return SERIES.find((title) => title.id === titleId)?.wantedEpisodeCount ?? 0;
}

// --- End of the W0 block. ---

// --- W1 Title page: the per-episode steps of Severance and two movies, Severance's episode files,
// the seasons a requester can ask for, and a requester account. Only the Title page reads these. ---

const W1_SEVERANCE_RELEASE = 'Severance.S01.2160p.ATVP.WEB-DL.DDP5.1.HDR.H.265-FLUX';
const W1_SEVERANCE_S2_RELEASE = 'Severance.S02.2160p.ATVP.WEB-DL.DDP5.1.HDR.H.265-FLUX';
const W1_DUNE_RELEASE = 'Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.HDR.H.265-FLUX';
const W1_SUBTITLE_REASON = 'No Spanish subtitle met the score limit.';
const W1_SKIP_REASON = 'The file already uses AV1.';
const W1_DOWNLOAD_PHASE = 'DOWNLOADING';
const W1_SEVERANCE_SPEED_BPS = 12.4 * MIB;
const W1_OPPENHEIMER_SPEED_BPS = 18.2 * MIB;
export const W1_OPPENHEIMER_ID = 'M2';
const W1_EPISODE_SIZE = 4.2 * GIB;
const W1_SURROUND_CHANNELS = 6;
const W1_REQUESTER_ROLE = 'REQUESTER';

type W1Steps = PipelineRowResponse['steps'];
type W1Step = W1Steps['download'];

function w1Step(state: StepState, overrides: Partial<W1Step> = {}): W1Step {
	return { ...stepsNotRun().download, state, ...overrides };
}

/** Downloaded and imported from release, with subtitles found. */
function w1Imported(release: string, at: string): W1Steps {
	return {
		download: w1Step(StepState.DONE, { at, release }),
		import: w1Step(StepState.DONE, { at, release }),
		subtitles: w1Step(StepState.DONE, { at }),
		transcode: w1Step(StepState.SKIPPED, { at, reason: W1_SKIP_REASON })
	};
}

/** The steps of the rows the Title page screens show. Other rows keep steps that never ran. */
function w1Steps(titleId: string | undefined, episodeId: string | null | undefined): W1Steps {
	const imported = ago(DAY_MS);
	switch (episodeId ?? titleId) {
		case 'M1':
			return {
				...w1Imported(W1_DUNE_RELEASE, imported),
				transcode: w1Step(StepState.RUNNING, {
					at: ago(10 * MINUTE_MS),
					jobId: 'J1',
					agentId: 'gpu-box',
					phase: JobState.ENCODING,
					percent: 41,
					secondsLeft: 540
				})
			};
		case W1_OPPENHEIMER_ID:
			return {
				...stepsNotRun(),
				download: w1Step(StepState.RUNNING, {
					at: ago(20 * MINUTE_MS),
					release: 'Oppenheimer.2023.1080p.BluRay.DDP5.1.x264-ZQ',
					phase: W1_DOWNLOAD_PHASE,
					percent: 42,
					speedBps: W1_OPPENHEIMER_SPEED_BPS,
					secondsLeft: 240
				})
			};
		case 'S1-S2E1':
			return {
				...w1Imported(W1_SEVERANCE_S2_RELEASE, imported),
				subtitles: w1Step(StepState.FAILED, { at: ago(HOUR_MS), reason: W1_SUBTITLE_REASON })
			};
		case 'S1-S2E2':
			return {
				...w1Imported(W1_SEVERANCE_S2_RELEASE, imported),
				transcode: w1Step(StepState.RUNNING, {
					at: ago(5 * MINUTE_MS),
					phase: JobState.ENCODING,
					percent: 41
				})
			};
		case 'S1-S2E3':
			return {
				...stepsNotRun(),
				download: w1Step(StepState.RUNNING, {
					at: ago(30 * MINUTE_MS),
					release: W1_SEVERANCE_S2_RELEASE,
					phase: W1_DOWNLOAD_PHASE,
					percent: 64,
					speedBps: W1_SEVERANCE_SPEED_BPS,
					secondsLeft: 360
				})
			};
	}
	if (episodeId?.startsWith('S1-S1E')) return w1Imported(W1_SEVERANCE_RELEASE, ago(30 * DAY_MS));
	return stepsNotRun();
}

function w1Episodes(season: number, numbers: number[]): MediaFileResponse[] {
	return numbers.map((number) => ({
		id: `F-S1-S${season}E${number}`,
		title: SERIES_ID,
		available: true,
		episodes: [{ episode: `S1-S${season}E${number}`, season, number }],
		importedAt: ago(DAY_MS),
		mediaInfo: {
			bitrateKbps: 16_000,
			container: 'mkv',
			durationSeconds: 3_300,
			hdr: 'HDR10',
			height: 2160,
			width: 3840,
			streams: [
				{
					bitDepth: 0,
					bitrateKbps: 640,
					channels: W1_SURROUND_CHANNELS,
					codec: 'eac3',
					default: true,
					forced: false,
					image: false,
					index: 1,
					kind: StreamKind.AUDIO,
					language: 'eng'
				}
			]
		},
		origin: REQUEST_ORIGIN,
		path: `/media/tv/Severance/Season ${season}/Severance S0${season}E0${number}.mkv`,
		quality: WEB_DL_2160,
		releaseName: season === 1 ? W1_SEVERANCE_RELEASE : W1_SEVERANCE_S2_RELEASE,
		rootFolder: '/media/tv',
		size: W1_EPISODE_SIZE,
		transcoded: false
	}));
}

/** Severance's files: all of season 1, and the first two episodes of season 2. */
export function w1SeriesFiles(): MediaFileResponse[] {
	return [...w1Episodes(1, [1, 2, 3, 4, 5, 6, 7, 8, 9]), ...w1Episodes(2, [1, 2])];
}

/** Season 1 is monitored, and another user asked for season 3. */
export const W1_REQUEST_SEASONS: TitleSeasonsResponse = {
	seasons: [
		{ number: 1, monitored: true, requested: false },
		{ number: 2, monitored: false, requested: false },
		{ number: 3, monitored: false, requested: true }
	]
};

export const W1_REQUESTER: MeResponse = {
	id: 'U2',
	displayName: 'Maya Lin',
	username: 'maya',
	localAdmin: false,
	role: W1_REQUESTER_ROLE,
	setupInProgress: false,
	permissions: {
		autoApproveMovies: false,
		autoApproveTv: false,
		reportIssues: true,
		viewOthersRequests: false,
		manageFiles: false
	}
};

export const W1_NO_FILE_ACCESS: TitleAccessResponse = { manageFiles: false };

// --- End of the W1 block. ---

function row(overrides: Partial<PipelineRowResponse>): PipelineRowResponse {
	return {
		titleId: MOVIE_ID,
		episodeId: null,
		season: 0,
		number: 0,
		downloadId: null,
		stage: Stage.REQUESTED,
		failed: false,
		detail: '',
		updatedAt: ago(HOUR_MS),
		...w0PipelineFields(),
		steps: w1Steps(overrides.titleId ?? MOVIE_ID, overrides.episodeId),
		...overrides
	};
}

function episodeRows(seriesId: string, season: number, stages: Stage[]): PipelineRowResponse[] {
	return stages.map((stage, index) =>
		row({
			titleId: seriesId,
			episodeId: `${seriesId}-S${season}E${index + 1}`,
			season,
			number: index + 1,
			stage,
			detail: stage === Stage.DOWNLOADING ? '12.4 MB/s · 6 min left' : '',
			subs:
				stage === Stage.AVAILABLE
					? { state: SubsState.SETTLED, satisfied: [ENGLISH], missing: [] }
					: undefined
		})
	);
}

export const PIPELINE: PipelineRowResponse[] = [
	row({
		titleId: 'M1',
		stage: Stage.AVAILABLE,
		updatedAt: ago(20 * MINUTE_MS),
		subs: { state: SubsState.SETTLED, satisfied: [ENGLISH], missing: ['es'] },
		transcode: { state: TranscodeState.RUNNING, jobId: 'J1', reason: '', savedPercent: null }
	}),
	row({
		titleId: 'M2',
		stage: Stage.DOWNLOADING,
		downloadId: 'D1',
		detail: '18.2 MB/s · 4 min left',
		percent: W3_DOWNLOAD_PERCENT,
		updatedAt: ago(2 * MINUTE_MS)
	}),
	row({
		titleId: 'M3',
		stage: Stage.SEARCHING,
		detail: '7 of 9 trackers answered',
		updatedAt: ago(MINUTE_MS)
	}),
	row({
		titleId: 'M4',
		stage: Stage.SEARCHING,
		failed: true,
		detail: 'No release met the profile',
		updatedAt: ago(3 * HOUR_MS)
	}),
	row({ titleId: 'M5', stage: Stage.REQUESTED, updatedAt: ago(5 * HOUR_MS) }),
	row({ titleId: 'M6', stage: Stage.AVAILABLE, updatedAt: ago(2 * DAY_MS) }),
	...episodeRows('S1', 1, Array(9).fill(Stage.AVAILABLE)),
	...episodeRows('S1', 2, [Stage.AVAILABLE, Stage.AVAILABLE, Stage.DOWNLOADING, Stage.SEARCHING]),
	...episodeRows('S2', 1, Array(6).fill(Stage.AVAILABLE)),
	...episodeRows('S3', 1, [Stage.AVAILABLE, Stage.AVAILABLE, Stage.IMPORTING])
];

/** Rows still moving through the pipeline: what "Live now" and the Activity badge show. */
export const ACTIVE_PIPELINE = PIPELINE.filter(
	(entry) => entry.stage !== Stage.AVAILABLE && entry.stage !== Stage.REQUESTED && !entry.failed
);

/** See the "W2 shell and events" block at the end of this file. */
export const ATTENTION: AttentionItemResponse[] = needsYouItems();

function request(overrides: Partial<RequestResponse>): RequestResponse {
	return {
		id: 'R1',
		kind: MediaKind.MOVIE,
		tmdbId: 1,
		titleId: null,
		scope: RequestScope.MOVIE,
		seasons: [],
		profileId: 'P1',
		requester: REQUESTERS[0],
		status: RequestStatus.PENDING,
		createdAt: ago(30 * MINUTE_MS),
		decidedAt: null,
		decidedBy: null,
		declineReason: '',
		failureReason: '',
		availableItems: 0,
		totalItems: 1,
		...overrides
	};
}

export const REQUESTS: RequestResponse[] = [
	request({ id: 'R1', tmdbId: 101 }),
	request({
		id: 'R2',
		kind: MediaKind.SERIES,
		tmdbId: 102,
		scope: RequestScope.SEASONS,
		seasons: [1, 2],
		requester: REQUESTERS[1],
		createdAt: ago(4 * HOUR_MS),
		totalItems: 16
	}),
	request({
		id: 'R3',
		tmdbId: 103,
		requester: REQUESTERS[1],
		createdAt: ago(DAY_MS),
		status: RequestStatus.FAILED,
		failureReason: LONG_REQUEST_REASON
	})
];

/** The approved request behind Dune's "Requested by" chip. */
export const TITLE_REQUEST = request({
	id: 'R4',
	tmdbId: 104,
	titleId: MOVIE_ID,
	status: RequestStatus.APPROVED,
	createdAt: ago(DAY_MS)
});

export const ISSUES: IssueResponse[] = [
	{
		id: 'I1',
		reporter: REQUESTERS[1],
		titleId: SERIES_ID,
		titleName: 'Severance',
		episodeId: 'E102',
		episode: { id: 'E102', season: 1, number: 2, name: 'Half Loop' },
		kind: 'AUDIO',
		text: 'The audio drifts out of sync about twenty minutes in.',
		status: 'OPEN',
		action: '',
		comments: 2,
		createdAt: ago(2 * HOUR_MS),
		resolvedAt: null,
		resolvedBy: ''
	},
	{
		id: 'I2',
		reporter: REQUESTERS[0],
		titleId: MOVIE_ID,
		titleName: 'Dune: Part Two',
		episodeId: null,
		kind: 'SUBTITLE',
		text: 'The English subtitles are for a different cut.',
		status: 'ACTION_PENDING',
		action: 'RERUN_SUBTITLES',
		comments: 0,
		createdAt: ago(DAY_MS),
		resolvedAt: null,
		resolvedBy: ''
	}
];

export function issueList(params: URLSearchParams): IssueListResponse {
	const statuses = params.getAll('status');
	const items = ISSUES.filter((issue) => statuses.length === 0 || statuses.includes(issue.status));
	return { items: params.get('count') === 'true' ? [] : items, total: items.length };
}

export function issueThread(id: string): IssueThreadResponse | undefined {
	const issue = ISSUES.find((candidate) => candidate.id === id);
	if (!issue) return undefined;
	const comments = [
		{
			id: 'C1',
			author: ME_AUTHOR,
			body: 'Which player are you watching on?',
			createdAt: ago(HOUR_MS)
		},
		{
			id: 'C2',
			author: issue.reporter,
			body: 'The living room TV.',
			createdAt: ago(30 * MINUTE_MS)
		}
	];
	return { issue, comments: comments.slice(0, issue.comments) };
}

const REQUEST_COUNTS = [
	{ status: RequestStatus.PENDING, count: REQUESTS.length },
	{ status: RequestStatus.APPROVED, count: 4 },
	{ status: RequestStatus.AVAILABLE, count: 12 },
	{ status: RequestStatus.DECLINED, count: 1 }
];

export function requestList(params: URLSearchParams): RequestListResponse {
	const titleId = params.get('titleId');
	const items = titleId ? [TITLE_REQUEST].filter((r) => r.titleId === titleId) : REQUESTS;
	return { items, total: items.length, counts: REQUEST_COUNTS };
}

export function requestById(id: string): RequestResponse | undefined {
	return [...REQUESTS, TITLE_REQUEST].find((r) => r.id === id);
}

const REQUESTED_MEDIA: Record<number, Pick<DiscoverDetailResponse, 'name' | 'year' | 'kind'>> = {
	101: { name: 'The Zone of Interest', year: 2023, kind: MediaKind.MOVIE },
	102: { name: 'Shōgun', year: 2024, kind: MediaKind.SERIES },
	103: { name: 'Anatomy of a Fall', year: 2023, kind: MediaKind.MOVIE },
	104: { name: 'Dune: Part Two', year: 2024, kind: MediaKind.MOVIE }
};

export const TRENDING: DiscoverResponse = {
	trending: true,
	items: [...MOVIES, ...SERIES].map((title, index) => ({
		tmdbId: index + 1,
		kind: title.kind,
		name: title.name,
		year: title.year,
		overview: '',
		inLibrary: true,
		titleId: title.id,
		posterUrl: poster(title.id)
	}))
};

export const WANTED_LANGUAGES: WantedLanguagesResponse = {
	available: [
		{ code: ENGLISH, name: 'English' },
		{ code: 'es', name: 'Spanish' }
	],
	languages: [{ language: ENGLISH, forced: false, hearingImpaired: false }]
};

export const EPISODE_GROUPS: EpisodeGroupResponse[] = [];

export function fileSubtitles(mediaFileId: string): FileSubtitlesResponse {
	return { mediaFile: mediaFileId, coverage: [], subtitles: [] };
}

export function discoverDetail(tmdbId: number): DiscoverDetailResponse {
	const media = REQUESTED_MEDIA[tmdbId];
	return {
		...media,
		tmdbId,
		overview: '',
		inLibrary: false,
		titleId: null,
		posterUrl: null,
		seasons: []
	};
}

const WEB_DL_2160: Quality = {
	id: 19,
	name: 'WEBDL-2160p',
	resolution: 2160,
	revision: 1,
	source: 'WEBDL'
};
const BLURAY_1080: Quality = {
	id: 7,
	name: 'Bluray-1080p',
	resolution: 1080,
	revision: 1,
	source: 'BLURAY'
};
const WEB_DL_1080: Quality = {
	id: 3,
	name: 'WEBDL-1080p',
	resolution: 1080,
	revision: 1,
	source: 'WEBDL'
};

function download(overrides: Partial<DownloadResponse>): DownloadResponse {
	return {
		id: 'D1',
		title: 'M2',
		titleName: 'Oppenheimer',
		releaseName: 'Oppenheimer.2023.2160p.UHD.BluRay.REMUX.HDR.HEVC.DTS-HD.MA.5.1-FGT',
		indexer: 'BeyondHD',
		infoHash: 'abc',
		episodes: [],
		state: DownloadState.DOWNLOADING,
		progress: 0.42,
		speedBps: 18.2 * MIB,
		uploadBps: 1.6 * MIB,
		etaSeconds: 240,
		ratio: 0.1,
		sizeBytes: 64 * GIB,
		seedingMode: SeedingMode.SEED_UNTIL_GOALS,
		quality: WEB_DL_2160,
		cfScore: 1500,
		override: false,
		grabbedAt: ago(10 * MINUTE_MS),
		trigger: GRAB_TRIGGER,
		...overrides
	};
}

export const DOWNLOADS: DownloadResponse[] = [
	download({}),
	download({
		id: 'D2',
		title: 'S1',
		titleName: 'Severance',
		releaseName: 'Severance.S02E03.Who.Is.Alive.1080p.ATVP.WEB-DL.DDP5.1.Atmos.H.264-FLUX',
		indexer: 'TorrentLeech',
		episodes: ['S1-S2E3'],
		progress: 0.71,
		speedBps: 12.4 * MIB,
		etaSeconds: 360,
		sizeBytes: 3.2 * GIB,
		quality: WEB_DL_1080
	}),
	download({
		id: 'D3',
		title: 'M6',
		titleName: 'The Holdovers',
		releaseName: 'The.Holdovers.2023.1080p.BluRay.x264-SPARKS',
		indexer: 'IPTorrents',
		state: DownloadState.SEEDING,
		progress: 1,
		speedBps: 0,
		etaSeconds: 0,
		ratio: 0.8,
		uploadBps: 2.4 * MIB,
		sizeBytes: 11 * GIB,
		quality: BLURAY_1080,
		completedAt: ago(DAY_MS)
	})
];

function device(name: string, ok: boolean): AgentResponse['devices'][number] {
	return {
		id: name,
		name,
		vendor: 'NVIDIA',
		driver: '560.35',
		healthy: true,
		maxSessions: 3,
		slots: 2,
		capabilities: [Capability.ENC_HEVC_10, Capability.ENC_AV1_10, Capability.WHISPER_VULKAN].map(
			(capability) => ({
				capability,
				ok,
				error: ok ? '' : FAILED_CHECK_REASON,
				testedAt: ago(DAY_MS)
			})
		)
	};
}

export const AGENTS: AgentResponse[] = [
	{
		id: 'G1',
		hostname: 'studio-pc',
		version: '1.0.0',
		ffmpegVersion: '7.1',
		online: true,
		draining: false,
		lastSeenAt: NOW,
		lifetimeSavedBytes: 812 * GIB,
		usableSlots: 2,
		mode: TransferMode.DOWNLOAD_FIRST,
		scratchFreeBytes: 420 * GIB,
		slotsOverride: null,
		throughputBps: 110 * MIB,
		devices: [device('RTX 4080', true)]
	},
	{
		id: 'G2',
		hostname: 'basement-gpu',
		version: '1.0.0',
		ffmpegVersion: '7.1',
		online: false,
		draining: false,
		lastSeenAt: ago(2 * HOUR_MS),
		lifetimeSavedBytes: 96 * GIB,
		usableSlots: 1,
		mode: TransferMode.DIRECT_READ,
		scratchFreeBytes: 80 * GIB,
		slotsOverride: 1,
		throughputBps: 40 * MIB,
		devices: [device('GTX 1660', false)]
	}
];

function job(overrides: Partial<JobResponse>): JobResponse {
	return {
		id: 'J1',
		kind: JobKind.TRANSCODE,
		state: JobState.ENCODING,
		title: 'M1',
		titleName: 'Dune: Part Two',
		fileName: 'Dune Part Two (2024).mkv',
		episodes: '',
		mediaFile: 'F1',
		agent: 'G1',
		agentName: 'studio-pc',
		attempt: 1,
		maxAttempts: 3,
		error: '',
		finishedAt: null,
		notBefore: null,
		origin: JobOrigin.DOWNLOAD,
		prefetched: false,
		progress: 0.41,
		queuedAt: ago(HOUR_MS),
		targetCodec: 'HEVC',
		language: '',
		...overrides
	};
}

function calibration(encoder: string, qualityArg: string, max: number, values: number[]) {
	const [archive, high, balanced, small] = values;
	return {
		encoder,
		qualityArg,
		min: 1,
		max,
		presets: {
			[Preset.ARCHIVE]: archive,
			[Preset.HIGH]: high,
			[Preset.BALANCED]: balanced,
			[Preset.SMALL]: small
		}
	};
}

export const TRANSCODE_SETTINGS: TranscodeSettingsResponse = {
	enabled: true,
	targetCodec: TargetCodec.HEVC_10,
	preset: Preset.HIGH,
	bitrateCapsMbps: {
		[ResolutionClass.UHD]: 25,
		[ResolutionClass.FHD]: 10,
		[ResolutionClass.HD]: 5,
		[ResolutionClass.SD]: 2
	},
	skipAlreadyTarget: true,
	skipLowBitrate: true,
	lowBitratePct: 50,
	minSavingPct: 15,
	encoderOverrides: { hevc_qsv: 22 },
	transferCap: 2,
	defaultSlotsPerGpu: 1,
	encoders: [
		calibration('av1_nvenc', 'cq', 51, [24, 28, 32, 36]),
		calibration('hevc_nvenc', 'cq', 51, [19, 23, 26, 29]),
		calibration('hevc_qsv', 'global_quality', 51, [20, 23, 26, 29]),
		calibration('libsvtav1', 'crf', 63, [22, 28, 32, 38])
	]
};

export const TRANSCODE_BACKLOG: BacklogResponse = {
	backlog: 38,
	eligible: 412,
	skipped: { [SkipReason.ALREADY_TARGET]: 120, [SkipReason.NO_CAPABLE_AGENT]: 4 }
};

export const JOBS: JobListResponse = {
	backlog: TRANSCODE_BACKLOG.backlog,
	skipped: TRANSCODE_BACKLOG.skipped,
	counts: {},
	total: 2,
	jobs: [
		job({}),
		job({
			id: 'J2',
			state: JobState.QUEUED,
			title: 'M6',
			titleName: 'The Holdovers',
			fileName: 'The Holdovers (2023).mkv',
			agent: null,
			agentName: '',
			progress: 0
		})
	]
};

const PROFILE_1080 = 'P1';

export const PROFILES: ProfileSummaryResponse[] = [
	{ id: PROFILE_1080, name: '1080p', upgradeAllowed: true },
	{ id: 'P2', name: '2160p', upgradeAllowed: true }
];

function indexer(overrides: Partial<IndexerResponse>): IndexerResponse {
	return {
		id: 1,
		name: 'BeyondHD',
		status: IndexerStatus.OK,
		privacy: IndexerPrivacy.PRIVATE,
		averageResponseMs: 420,
		priority: 25,
		minSeeders: 1,
		lastError: '',
		seedingOverride: SeedingOverride.USE_GLOBAL,
		caps: { categories: [], movieParams: [], movieSearch: true, tvParams: [], tvSearch: true },
		...overrides
	};
}

export const INDEXERS: IndexerListResponse = {
	prowlarrUrl: 'http://prowlarr:9696',
	lastSyncedAt: ago(HOUR_MS),
	indexers: [
		indexer({}),
		indexer({ id: 2, name: 'TorrentLeech', averageResponseMs: 880 }),
		indexer({
			id: 3,
			name: 'IPTorrents',
			status: IndexerStatus.FAILING,
			lastError: 'HTTP 503 from the tracker',
			failingSince: ago(2 * HOUR_MS),
			averageResponseMs: 2400
		})
	]
};

export const INDEXER_OPTIONS: IndexerOptionsResponse = {
	resultCacheMinutes: 30,
	searchTimeoutSeconds: 30,
	syncIntervalMinutes: 60
};

export const NOTIFICATIONS: NotificationListResponse = {
	unreadCount: 1,
	notifications: [
		{
			id: 'N1',
			kind: NOTIFICATION_KIND,
			title: 'The Holdovers is available',
			body: '',
			link: '/titles/M6',
			read: false,
			createdAt: ago(2 * DAY_MS),
			resolvedAt: null
		}
	]
};

export const TIMELINE: TimelineEntryResponse[] = [
	{
		eventId: 'E3',
		at: ago(20 * MINUTE_MS),
		type: 'library.ItemAvailable',
		text: 'Available in Jellyfin',
		detail: '',
		episodes: [],
		severity: Severity.INFO,
		milestone: true
	},
	{
		eventId: 'E2',
		at: ago(2 * HOUR_MS),
		type: 'acquisition.ReleaseRejected',
		text: 'Rejected: blocked file inside the release',
		detail: 'Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-FLUX.rar',
		episodes: [],
		severity: Severity.WARN,
		milestone: false
	},
	{
		eventId: 'E1',
		at: ago(DAY_MS),
		type: 'requests.RequestApproved',
		text: 'Requested by Maya Lin',
		detail: '',
		episodes: [],
		severity: Severity.INFO,
		milestone: true
	}
];

export const COVERAGE: TitleCoverageResponse[] = [
	{ title: 'S1', episodesWithFile: 11, episodesAvailable: 11, sizeBytes: 58 * GIB },
	{ title: 'S2', episodesWithFile: 6, episodesAvailable: 6, sizeBytes: 24 * GIB },
	{ title: 'S3', episodesWithFile: 2, episodesAvailable: 2, sizeBytes: 9 * GIB },
	{ title: 'S4', episodesWithFile: 9, episodesAvailable: 9, sizeBytes: 31 * GIB }
].map((coverage) => ({ ...coverage, episodesWanted: w0WantedEpisodes(coverage.title) }));

export function mediaFile(titleId: string): MediaFileResponse {
	return {
		id: `F-${titleId}`,
		title: titleId,
		available: true,
		episodes: [],
		importedAt: ago(DAY_MS),
		mediaInfo: {
			bitrateKbps: 18_000,
			container: 'mkv',
			durationSeconds: 9_960,
			hdr: 'HDR10',
			height: 2160,
			width: 3840,
			streams: []
		},
		origin: REQUEST_ORIGIN,
		path: `/media/movies/${titleId}.mkv`,
		quality: WEB_DL_2160,
		releaseName: 'Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.HDR.H.265-FLUX',
		rootFolder: '/media/movies',
		size: 21 * GIB,
		transcoded: false
	};
}

/** Movies with a file: the available ones. */
export const FILED_MOVIES = ['M1', 'M6'];

export function cutoffStatus(titleId: string): CutoffStatusResponse[] {
	return FILED_MOVIES.filter((id) => id === titleId).map((id) => ({
		file: mediaFile(id).id,
		quality: WEB_DL_2160,
		cfScore: 1800,
		cutoffMet: true,
		upgradesAllowed: true
	}));
}

function release(overrides: Partial<ReleaseDecision>): ReleaseDecision {
	return {
		release: 'X1',
		name: 'Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.Atmos.7.1-FGT',
		indexer: 'BeyondHD',
		infoHash: 'x1',
		quality: WEB_DL_2160,
		cfScore: 2100,
		formats: ['DV', 'HDR10', 'Atmos'],
		features: [],
		freeleech: false,
		rank: 1,
		rejections: null,
		seeders: 128,
		sizeBytes: 78 * GIB,
		publishedAt: ago(DAY_MS),
		...overrides
	};
}

export const SEARCH_ID = 'SEARCH1';

export const SEARCH: SearchResponse = {
	searchId: SEARCH_ID,
	title: MOVIE_ID,
	trigger: SEARCH_TRIGGER_INTERACTIVE,
	startedAt: NOW,
	cancelled: false,
	completed: false,
	profile: {
		id: PROFILE_1080,
		name: '2160p',
		cutoff: 'WEBDL-2160p',
		penalizedFormats: ['LQ'],
		buckets: [
			{ name: 'WEBDL-2160p', qualityIds: [WEB_DL_2160.id], meetsCutoff: true },
			{ name: 'Bluray-1080p', qualityIds: [BLURAY_1080.id], meetsCutoff: false },
			{ name: 'WEBDL-1080p', qualityIds: [WEB_DL_1080.id], meetsCutoff: false }
		]
	},
	indexers: [
		{ name: 'BeyondHD', status: SEARCH_INDEXER.DONE, message: '' },
		{ name: 'TorrentLeech', status: SEARCH_INDEXER.DONE, message: '' },
		{ name: 'IPTorrents', status: SEARCH_INDEXER.FAILED, message: 'HTTP 503' },
		{ name: 'PassThePopcorn', status: SEARCH_INDEXER.PENDING, message: '' }
	],
	releases: [
		release({ features: ['DOLBY_VISION', 'HDR', 'ATMOS', 'LOSSLESS_AUDIO'] }),
		release({
			release: 'X2',
			name: 'Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-FLUX',
			indexer: 'TorrentLeech',
			cfScore: 1800,
			formats: ['DV', 'HDR10'],
			features: ['DOLBY_VISION', 'HDR', 'ATMOS'],
			freeleech: true,
			rank: 2,
			seeders: 412,
			sizeBytes: 24 * GIB
		}),
		release({
			release: 'X3',
			name: 'Dune.Part.Two.2024.1080p.BluRay.x264-SPARKS',
			quality: BLURAY_1080,
			cfScore: 400,
			formats: ['x264'],
			rank: 3,
			seeders: 96,
			sizeBytes: 14 * GIB
		}),
		release({
			release: 'X4',
			name: 'Dune.Part.Two.2024.1080p.WEBRip.x265-YTS',
			quality: WEB_DL_1080,
			cfScore: -10000,
			formats: ['LQ'],
			rank: 4,
			seeders: 2048,
			sizeBytes: 2.1 * GIB,
			rejections: [
				{ reason: 'FORMAT_SCORE', message: 'Format score -10000 below minimum 0', temporary: false }
			]
		})
	]
};

export const SERIES_SEARCH_ID = 'SEARCH2';

/** An interactive search of Severance season 1: a pack, one of its episodes and a season-2 episode. */
export const SERIES_SEARCH: SearchResponse = {
	...SEARCH,
	searchId: SERIES_SEARCH_ID,
	title: SERIES_ID,
	completed: true,
	indexers: SEARCH.indexers.map((indexer) => ({ ...indexer, status: SEARCH_INDEXER.DONE })),
	releases: [
		release({
			release: 'Y1',
			name: 'Severance.S01.2160p.ATVP.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-FLUX',
			cfScore: 1800,
			formats: ['DV', 'HDR10'],
			features: ['DOLBY_VISION', 'HDR', 'ATMOS'],
			seeders: 212,
			sizeBytes: 58 * GIB
		}),
		release({
			release: 'Y2',
			name: 'Severance.S01E02.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb',
			indexer: 'TorrentLeech',
			quality: WEB_DL_1080,
			cfScore: 1700,
			formats: [],
			rank: 2,
			seeders: 64,
			sizeBytes: 3.2 * GIB
		}),
		release({
			release: 'Y3',
			name: 'Severance.S02E02.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb',
			indexer: 'TorrentLeech',
			quality: WEB_DL_1080,
			cfScore: 1700,
			formats: [],
			rank: 0,
			seeders: 301,
			sizeBytes: 3.4 * GIB,
			rejections: [
				{ reason: 'SEARCH_MISMATCH', message: "S02E02 wasn't searched for", temporary: false }
			]
		})
	]
};

// ---------------------------------------------------------------------------------------------
// W2 shell and events: "Needs you", the resolved line, the bell, the run log and the History page.
// ---------------------------------------------------------------------------------------------

function attention(
	overrides: Partial<AttentionItemResponse> & Pick<AttentionItemResponse, 'id' | 'kind' | 'ref'>
): AttentionItemResponse {
	return {
		action: AttentionAction.OPEN_TITLE,
		text: '',
		titleId: null,
		openedAt: ago(HOUR_MS),
		tier: AttentionTier.NEEDS_YOU,
		cause: AttentionCause.PIPELINE_FAILED,
		scope: '',
		subject: '',
		jobId: null,
		dismissible: true,
		mutable: false,
		resolvedAt: null,
		...overrides
	};
}

function needsYouItems(): AttentionItemResponse[] {
	return [
		attention({
			id: 'A4',
			kind: AttentionKind.ISSUE_OPEN,
			ref: 'I1',
			titleId: 'S1',
			scope: 'S01E02',
			cause: AttentionCause.ISSUE_AUDIO,
			action: AttentionAction.REGRAB,
			text: 'Audio issue reported: the audio drifts out of sync about twenty minutes in',
			openedAt: ago(2 * HOUR_MS),
			dismissible: false
		}),
		attention({
			id: 'A3',
			kind: AttentionKind.AGENT_OFFLINE,
			ref: 'G2',
			subject: 'basement-gpu',
			cause: AttentionCause.AGENT_OFFLINE,
			action: AttentionAction.VIEW_AGENT,
			text: 'Offline. Its jobs wait for another agent.',
			openedAt: ago(2 * HOUR_MS)
		}),
		attention({
			id: 'A5',
			kind: AttentionKind.IMPORT_STOPPED,
			ref: 'D9',
			titleId: 'S3',
			scope: 'S01E03',
			cause: AttentionCause.IMPORT_NEEDS_MAPPING,
			action: AttentionAction.MAP_FILES,
			text: 'Import stopped: no video file matches an episode',
			openedAt: ago(12 * HOUR_MS),
			mutable: true
		}),
		attention({
			id: 'A1',
			kind: AttentionKind.REQUEST_PENDING,
			ref: 'R1',
			cause: AttentionCause.REQUEST,
			action: AttentionAction.APPROVE,
			text: 'Movie request waiting for approval',
			openedAt: ago(30 * MINUTE_MS),
			dismissible: false
		}),
		attention({
			id: 'A2',
			kind: AttentionKind.PIPELINE_FAILED,
			ref: 'M4',
			titleId: 'M4',
			tier: AttentionTier.WATCHING,
			cause: AttentionCause.NO_ACCEPTED_RELEASE,
			action: AttentionAction.SEARCH_AGAIN,
			text: 'No release met the profile. Magpie searches again every day.',
			openedAt: ago(6 * DAY_MS),
			mutable: true
		})
	];
}

const BELL: NotificationResponse[] = [
	{
		id: 'N2',
		kind: 'AGENT_OFFLINE',
		title: 'basement-gpu offline',
		body: 'It stopped answering. Its jobs go to other agents.',
		link: '/activity/agents',
		read: false,
		createdAt: ago(2 * HOUR_MS),
		resolvedAt: null
	},
	{
		id: 'N3',
		kind: 'SERVICE_UNREACHABLE',
		title: 'qBittorrent unreachable',
		body: 'connection refused',
		link: '/settings/connections',
		read: false,
		createdAt: ago(5 * HOUR_MS),
		resolvedAt: ago(4 * HOUR_MS)
	},
	...NOTIFICATIONS.notifications
];

/** The bell asks for its unread notices and for its newest page. */
export function bellPage(params: URLSearchParams): NotificationListResponse {
	const unread = BELL.filter((item) => !item.read && !item.resolvedAt);
	return {
		notifications: params.get('unread') === 'true' ? unread : BELL,
		unreadCount: unread.length
	};
}

export const RESOLVED_ATTENTION: AttentionItemResponse[] = [
	attention({
		id: 'X1',
		kind: AttentionKind.SERVICE_DOWN,
		ref: 'QBITTORRENT',
		subject: 'qBittorrent',
		cause: AttentionCause.SERVICE_DOWN,
		action: AttentionAction.OPEN_SETTINGS,
		text: 'qBittorrent unreachable',
		openedAt: ago(5 * HOUR_MS),
		resolvedAt: ago(4 * HOUR_MS)
	})
];

let historyEvent = 0;

function step(
	overrides: Partial<HistoryEntryResponse> & Pick<HistoryEntryResponse, 'type' | 'text' | 'at'>
): HistoryEntryResponse {
	historyEvent += 1;
	return {
		eventId: `H${String(historyEvent).padStart(3, '0')}`,
		severity: Severity.INFO,
		episodes: [],
		detail: '',
		milestone: false,
		titleId: null,
		titleName: '',
		topic: '',
		topicName: '',
		...overrides
	};
}

const STATION_ELEVEN = { titleId: 'S4', titleName: 'Station Eleven' };
const station = (n: number) => `S4-S1E${n}`;
const SEASON_ONE = [1, 2, 3, 4, 5, 6, 7, 8, 9].map(station);
const QBITTORRENT = { topic: 'SERVICE:QBITTORRENT', topicName: 'qBittorrent' };
const BASEMENT_GPU = { topic: 'AGENT:G2', topicName: 'basement-gpu' };

/** Newest first, the way the server pages it: three runs today and two yesterday. */
export const HISTORY: HistoryEntryResponse[] = [
	step({
		...STATION_ELEVEN,
		type: 'library.FileTranscoded',
		text: 'Transcoded, saved 41%',
		episodes: SEASON_ONE,
		at: ago(40 * MINUTE_MS)
	}),
	step({
		...STATION_ELEVEN,
		type: 'library.ItemAvailable',
		text: 'Available in Jellyfin',
		episodes: SEASON_ONE,
		milestone: true,
		at: ago(55 * MINUTE_MS)
	}),
	step({
		...STATION_ELEVEN,
		type: 'subtitles.SubtitleAdded',
		text: 'Subtitle added: en',
		episodes: SEASON_ONE,
		at: ago(60 * MINUTE_MS)
	}),
	step({
		...STATION_ELEVEN,
		type: 'library.FileImported',
		text: 'Imported',
		episodes: SEASON_ONE,
		milestone: true,
		at: ago(70 * MINUTE_MS)
	}),
	step({
		...STATION_ELEVEN,
		type: 'acquisition.DownloadFailed',
		text: 'Download failed, looking for another release',
		severity: Severity.WARN,
		at: ago(100 * MINUTE_MS)
	}),
	step({
		...STATION_ELEVEN,
		type: 'acquisition.ReleaseGrabbed',
		text: 'Grabbed from BeyondHD',
		milestone: true,
		at: ago(110 * MINUTE_MS)
	}),
	step({
		...QBITTORRENT,
		type: 'platform.ServiceHealthChanged',
		text: 'Reachable again',
		at: ago(4 * HOUR_MS)
	}),
	step({
		...QBITTORRENT,
		type: 'platform.ServiceHealthChanged',
		text: 'Unreachable',
		detail: 'connection refused',
		severity: Severity.ERROR,
		at: ago(4 * HOUR_MS + 4 * MINUTE_MS)
	}),
	step({
		type: 'requests.RequestCreated',
		text: 'Maya Lin requested a movie',
		topic: 'REQUEST:R1',
		topicName: 'Movie request',
		milestone: true,
		at: ago(5 * HOUR_MS)
	}),
	step({
		...BASEMENT_GPU,
		type: 'transcode.AgentOffline',
		text: 'Agent offline',
		severity: Severity.WARN,
		at: ago(DAY_MS + 2 * HOUR_MS)
	}),
	step({
		titleId: 'S3',
		titleName: 'Chernobyl',
		type: 'library.ImportFailed',
		text: 'Import stopped',
		detail: 'no video file matches an episode',
		severity: Severity.ERROR,
		episodes: ['S3-S1E3'],
		milestone: true,
		at: ago(DAY_MS + 4 * HOUR_MS)
	})
];

// ---- W5 Home and Activity: the GPU board with named phases and a waiting job, and a queue that
// pages on the server. ----

const W5_QUEUED_JOBS = 12;
const W5_CHECKING_PROGRESS = 0.12;
const W5_FETCHED = 1;

const W5_BOARD_JOBS: JobResponse[] = [
	job({}),
	job({
		id: 'J3',
		state: JobState.CHECKING,
		title: 'M6',
		titleName: 'The Holdovers',
		fileName: 'The Holdovers (2023).mkv',
		mediaFile: 'F6',
		progress: W5_CHECKING_PROGRESS
	}),
	job({
		id: 'J4',
		state: JobState.FETCHING,
		title: 'M4',
		titleName: 'Aftersun',
		fileName: 'Aftersun (2022).mkv',
		mediaFile: 'F4',
		prefetched: true,
		progress: W5_FETCHED
	})
];

const W5_QUEUE: JobResponse[] = Array.from({ length: W5_QUEUED_JOBS }, (_, index) =>
	job({
		id: `Q${index + 1}`,
		state: JobState.QUEUED,
		title: 'S1',
		titleName: 'Severance',
		episodes: `S01E${String(index + 1).padStart(2, '0')}`,
		fileName: `Severance S01E${index + 1}.mkv`,
		mediaFile: `FQ${index + 1}`,
		agent: null,
		agentName: '',
		origin: JobOrigin.LIBRARY_SCAN,
		progress: 0
	})
);

/** The board without the queue, as the server lists it. */
export const W5_JOBS: JobListResponse = {
	...JOBS,
	counts: {
		[JobState.ENCODING]: 1,
		[JobState.CHECKING]: 1,
		[JobState.FETCHING]: 1,
		[JobState.QUEUED]: W5_QUEUED_JOBS
	},
	jobs: W5_BOARD_JOBS,
	total: W5_BOARD_JOBS.length
};

/** One page of the queue, from the offset and limit the client asks for. */
export function w5QueuePage(params: URLSearchParams): JobListResponse {
	const offset = Number(params.get('offset') ?? 0);
	const limit = Number(params.get('limit') ?? W5_QUEUED_JOBS);
	return { ...W5_JOBS, jobs: W5_QUEUE.slice(offset, offset + limit), total: W5_QUEUE.length };
}

// Live now: Severance's season 2 pack downloads two episodes under one Download, and Dune encodes.
const W5_PACK_DOWNLOAD = 'D2';
const W5_PACK_PERCENT = 71;
const W5_PACK_SECONDS_LEFT = 360;
const W5_PACK_EPISODES = ['S1-S2E3', 'S1-S2E4'];

function w5PackRow(entry: PipelineRowResponse): PipelineRowResponse {
	const steps = stepsNotRun();
	steps.download = w1Step(StepState.RUNNING, {
		at: ago(30 * MINUTE_MS),
		release: W1_SEVERANCE_S2_RELEASE,
		phase: W1_DOWNLOAD_PHASE,
		percent: W5_PACK_PERCENT,
		speedBps: W1_SEVERANCE_SPEED_BPS,
		secondsLeft: W5_PACK_SECONDS_LEFT
	});
	return { ...entry, stage: Stage.DOWNLOADING, downloadId: W5_PACK_DOWNLOAD, steps };
}

const W5_ENCODING_MOVIE = PIPELINE.filter((entry) => entry.titleId === 'M1');

/** What "Live now" and the Activity badge read: each Title once on Home, however many rows it has. */
export const W5_ACTIVE_PIPELINE: PipelineRowResponse[] = [
	...ACTIVE_PIPELINE.map((entry) =>
		W5_PACK_EPISODES.includes(entry.episodeId ?? '') ? w5PackRow(entry) : entry
	),
	...W5_ENCODING_MOVIE
];

// Requester Home: Maya asked for Severance season 2, which downloads while season 1 waits for a
// missing episode, and a movie request that an admin declined with a reason.
const W5_SEVERANCE_TMDB = 205;
const W5_DECLINED_TMDB = 206;
export const W5_DECLINE_REASON = 'Already in the library as a 4K remux.';

const W5_SEASON_REQUEST = request({
	id: 'R5',
	kind: MediaKind.SERIES,
	tmdbId: W5_SEVERANCE_TMDB,
	titleId: SERIES_ID,
	scope: RequestScope.SEASONS,
	seasons: [2],
	status: RequestStatus.APPROVED,
	createdAt: ago(10 * MINUTE_MS),
	totalItems: 4
});

const W5_DECLINED_REQUEST = request({
	id: 'R6',
	tmdbId: W5_DECLINED_TMDB,
	status: RequestStatus.DECLINED,
	declineReason: W5_DECLINE_REASON,
	createdAt: ago(2 * HOUR_MS),
	decidedAt: ago(HOUR_MS)
});

const W5_REQUESTED_MEDIA: Record<number, Pick<DiscoverDetailResponse, 'name' | 'year' | 'kind'>> = {
	[W5_SEVERANCE_TMDB]: { name: 'Severance', year: 2022, kind: MediaKind.SERIES },
	[W5_DECLINED_TMDB]: { name: 'Perfect Days', year: 2023, kind: MediaKind.MOVIE }
};

/** The requester's list: their two W5 requests around the shared ones. */
export function w5RequesterRequests(params: URLSearchParams): RequestListResponse {
	if (params.has('titleId')) return requestList(params);
	const items = [W5_SEASON_REQUEST, ...REQUESTS, W5_DECLINED_REQUEST];
	return { items, total: items.length, counts: REQUEST_COUNTS };
}

export function w5DiscoverDetail(tmdbId: number): DiscoverDetailResponse {
	const media = W5_REQUESTED_MEDIA[tmdbId];
	return media ? { ...discoverDetail(tmdbId), ...media } : discoverDetail(tmdbId);
}

/** The stage of each request's own seasons: season 2 downloads, whatever season 1 does. */
export function w5RequestStages(params: URLSearchParams): PipelineRowResponse[] {
	const ids = params.getAll('requests').flatMap((value) => value.split(','));
	const seasonTwo = PIPELINE.find((entry) => entry.episodeId === 'S1-S2E3');
	if (!ids.includes(W5_SEASON_REQUEST.id) || !seasonTwo) return [];
	return [{ ...w5PackRow(seasonTwo), requestId: W5_SEASON_REQUEST.id }];
}

// Notification destinations: one that sent, one whose last send failed, and one with no events.
const W5_KIND_SCOPE = { REQUESTER: 'REQUESTER', ADMIN: 'ADMIN' } as const;

export const W5_NOTIFICATION_KINDS: NotificationKindResponse[] = [
	{
		kind: 'REQUEST_APPROVED',
		label: 'Request approved',
		scope: W5_KIND_SCOPE.REQUESTER,
		optIn: false,
		default: false
	},
	{
		kind: 'TITLE_AVAILABLE',
		label: 'Title available',
		scope: W5_KIND_SCOPE.REQUESTER,
		optIn: false,
		default: false
	},
	{
		kind: 'DOWNLOAD_FAILED',
		label: 'Download failed',
		scope: W5_KIND_SCOPE.ADMIN,
		optIn: false,
		default: true
	},
	{
		kind: 'IMPORT_FAILED',
		label: 'Import failed',
		scope: W5_KIND_SCOPE.ADMIN,
		optIn: false,
		default: true
	},
	{
		kind: 'AGENT_OFFLINE',
		label: 'Agent offline',
		scope: W5_KIND_SCOPE.ADMIN,
		optIn: false,
		default: true
	}
];

function w5Destination(overrides: Partial<NotificationUrlResponse>): NotificationUrlResponse {
	return {
		id: 'N1',
		label: '',
		maskedUrl: 'ntfy://ntfy.sh/…',
		kinds: [],
		createdAt: ago(30 * DAY_MS),
		lastSentAt: null,
		lastError: '',
		...overrides
	};
}

export const W5_NOTIFICATION_URLS: NotificationUrlResponse[] = [
	w5Destination({
		id: 'N1',
		label: 'Phone',
		kinds: ['REQUEST_APPROVED', 'TITLE_AVAILABLE'],
		lastSentAt: ago(18 * MINUTE_MS)
	}),
	w5Destination({
		id: 'N2',
		label: 'Discord',
		maskedUrl: 'discord://…@…',
		kinds: ['DOWNLOAD_FAILED', 'IMPORT_FAILED', 'AGENT_OFFLINE'],
		lastSentAt: ago(HOUR_MS),
		lastError: 'The webhook answered 404 Not Found.'
	}),
	w5Destination({ id: 'N3', label: 'Email', maskedUrl: 'smtp://…@mail.example.com' })
];

// ---- end W5 ----
