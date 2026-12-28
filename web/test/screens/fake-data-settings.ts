// Fake data for the Settings and setup screens. Kept apart from fake-data.ts to limit merge conflicts.
import type {
	AcquisitionSettingsResponse,
	AgentSecretResponse,
	ApiKeyResponse,
	BackupResponse,
	ConnectionsResponse,
	CustomFormatResponse,
	DownloadOptionsResponse,
	HardlinkCheckResponse,
	LibraryScanResponse,
	MeResponse,
	MigrationResponse,
	QuotaResponse,
	SchedulesResponse,
	SearchOptionsResponse,
	ServiceHealthResponse,
	SetupProgressResponse,
	SignInSettings,
	StorageThresholdsResponse,
	SubtitleSettingsBody,
	TrashStatusResponse,
	UserResponse
} from '../../src/lib/sdk';
import { HealthStatus, SECRET_MASK, Service } from '../../src/lib/connections/services';
import { SeedingMode } from '../../src/lib/downloads/downloads';
import { LinkMode, MediaKind } from '../../src/lib/library/library';
import { StepOutcome, WIZARD_STEPS, WizardStep } from '../../src/lib/setup/steps';
import { ME, PROFILES } from './fake-data';

const HOUR_MINUTES = 60;
const TESTED_AT = '2026-10-11T11:57:00Z';

export const PROWLARR_ERROR =
	'Get "http://prowlarr:9696/api/v1/system/status": dial tcp 172.18.0.4:9696: connect: connection refused';
export const QBITTORRENT_ERROR =
	'Get "http://qbittorrent:8080/api/v2/app/version": dial tcp: lookup qbittorrent: no such host';

export const DOWNLOAD_OPTIONS: DownloadOptionsResponse = {
	blockedFilesEnabled: true,
	blockedPatterns: ['*.exe', '*.lnk', 'regex:sample'],
	metadataTimeoutMinutes: 10,
	stalledLimitMinutes: 6 * HOUR_MINUTES,
	seedingMode: SeedingMode.SEED_UNTIL_GOALS,
	seedRatio: 2,
	seedDays: 14
};

export const SEARCH_OPTIONS: SearchOptionsResponse = { searchOnAdd: true };

function health(service: Service, status: HealthStatus, error = ''): ServiceHealthResponse {
	return {
		service,
		status,
		version: status === HealthStatus.HEALTHY ? '5.2.1' : '',
		detail: '',
		error,
		checkedAt: TESTED_AT
	};
}

export const CONNECTIONS: ConnectionsResponse = {
	tmdb: { apiKey: SECRET_MASK },
	qbittorrent: {
		url: 'http://qbittorrent:8080',
		apiKey: SECRET_MASK,
		category: 'magpie',
		remotePath: '/data/torrents',
		localPath: '/downloads'
	},
	prowlarr: { url: 'http://prowlarr:9696', apiKey: SECRET_MASK },
	jellyfin: { url: 'http://jellyfin:8096', apiKey: SECRET_MASK },
	openSubtitles: { username: '', password: '' },
	health: [
		health(Service.TMDB, HealthStatus.HEALTHY),
		health(Service.QBITTORRENT, HealthStatus.HEALTHY),
		health(Service.PROWLARR, HealthStatus.HEALTHY),
		health(Service.JELLYFIN, HealthStatus.HEALTHY),
		health(Service.OPENSUBTITLES, HealthStatus.NOT_CONFIGURED)
	]
};

/** A probe of draft values: Prowlarr and qBittorrent fail, the rest pass. */
export function probe(service: string): ServiceHealthResponse {
	switch (service) {
		case 'prowlarr':
			return health(Service.PROWLARR, HealthStatus.UNHEALTHY, PROWLARR_ERROR);
		case 'qbittorrent':
			return health(Service.QBITTORRENT, HealthStatus.UNHEALTHY, QBITTORRENT_ERROR);
		default:
			return health(Service.TMDB, HealthStatus.HEALTHY);
	}
}

export const HARDLINK_CHECK: HardlinkCheckResponse = {
	downloadPath: '/downloads',
	rootFolders: [
		{
			id: 'R1',
			kind: MediaKind.MOVIE,
			path: '/media/movies',
			link: LinkMode.HARDLINK,
			titleCount: 212,
			reviewCount: 0
		},
		{
			id: 'R2',
			kind: MediaKind.SERIES,
			path: '/media/tv',
			link: LinkMode.HARDLINK,
			titleCount: 64,
			reviewCount: 0
		},
		{
			id: 'R3',
			kind: MediaKind.MOVIE,
			path: '/mnt/archive/movies',
			link: LinkMode.COPY,
			titleCount: 0,
			reviewCount: 3
		}
	]
};

export const LIBRARY_SCAN: LibraryScanResponse = {
	running: false,
	startedAt: '2026-10-10T03:00:00Z',
	finishedAt: '2026-10-10T03:04:00Z',
	found: 279,
	linked: 276,
	ignored: 0,
	reported: 279,
	renameMatched: false,
	error: ''
};

export const STORAGE_THRESHOLDS: StorageThresholdsResponse = {
	neverWatchedDays: 90,
	staleDays: 365,
	finishedSeasonDays: 180,
	largeGbPerHour: 8
};

export const QUALITY_SETTINGS: AcquisitionSettingsResponse = {
	defaultProfileId: PROFILES[0].id,
	defaultDelayMinutes: 0,
	settleWindowSeconds: 30,
	trashSyncEnabled: true,
	upgradesEnabled: true
};

export const TRASH_STATUS: TrashStatusResponse = {
	enabled: true,
	lastAttemptAt: TESTED_AT,
	lastSyncedAt: TESTED_AT
};

export const CUSTOM_FORMATS: CustomFormatResponse[] = [
	'WEB Tier 01',
	'WEB Tier 02',
	'Repack/Proper',
	'Block: HC.Subs'
].map((name, index) => ({
	id: `F${index}`,
	name,
	includeWhenRenaming: false,
	specs: [],
	trashId: name.startsWith('Block') ? undefined : `T${index}`
}));

export const SCHEDULES: SchedulesResponse = {
	rssIntervalMinutes: 15,
	missingSweepDays: 1,
	cutoffSweepDays: 7,
	pendingCheckMinutes: 1
};

export const SUBTITLE_SETTINGS: SubtitleSettingsBody = {
	autoSync: true,
	minScoreEpisode: 90,
	minScoreMovie: 70,
	upgradeCheckHours: 6,
	upgradeWindowDays: 7,
	whisperEnabled: false,
	whisperModel: 'large-v3-turbo'
};

export const SUBTITLE_QUOTA: QuotaResponse = {
	pausedUntil: null,
	problem: '',
	remaining: 14,
	resetAt: null,
	vip: false
};

export const AGENT_SECRET: AgentSecretResponse = {
	configured: true,
	masked: SECRET_MASK,
	secret: 'fake-agent-secret'
};

export const USER_DEFAULTS: UserResponse['permissions'] = {
	autoApproveMovies: false,
	autoApproveTv: false,
	manageFiles: false,
	reportIssues: true,
	viewOthersRequests: false
};

export const USERS: UserResponse[] = [
	{ ...ME, source: 'LOCAL', createdAt: TESTED_AT, disabled: false },
	...['Maya Lin', 'Theo Grant'].map((displayName, index) => ({
		id: `U${index + 2}`,
		displayName,
		username: displayName.split(' ')[0].toLowerCase(),
		localAdmin: false,
		role: 'REQUESTER' as const,
		permissions: USER_DEFAULTS,
		source: 'JELLYFIN',
		createdAt: TESTED_AT,
		disabled: false
	}))
];

export const SIGN_IN_SETTINGS: SignInSettings = { allowJellyfin: true };

export const API_KEYS: ApiKeyResponse[] = [
	{ id: 'K1', name: 'Everyfin', owner: ME.displayName, createdAt: TESTED_AT }
];

export const BACKUPS: BackupResponse[] = [
	{ name: 'magpie-2026-10-11.db', kind: 'DAILY', size: 48_200_000, createdAt: TESTED_AT },
	{ name: 'magpie-2026-10-10.db', kind: 'DAILY', size: 47_900_000, createdAt: TESTED_AT }
];

export const MIGRATION: MigrationResponse = {
	phase: 'SETUP',
	sources: [],
	paths: [],
	cutoverConfirmed: false,
	options: { renameFolders: false, importAliases: false },
	progress: { step: '', done: 0, total: 0 },
	error: '',
	failedStep: '',
	canCommit: false
};

/** The admin right after a reload in the middle of setup. */
export const SETUP_ME: MeResponse = { ...ME, setupInProgress: true };

const SETUP_DONE = [WizardStep.LOCAL_ADMIN, WizardStep.TMDB];

export const SETUP_PROGRESS: SetupProgressResponse = {
	active: true,
	steps: WIZARD_STEPS.map((spec) => ({
		step: spec.step,
		required: spec.required,
		outcome: SETUP_DONE.includes(spec.step) ? StepOutcome.DONE : StepOutcome.PENDING
	}))
};
