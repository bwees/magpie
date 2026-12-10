// Fake data for the Settings and setup screens (stream W4). Kept apart from fake-data.ts to limit merge conflicts.
import type {
	ConnectionsResponse,
	DownloadOptionsResponse,
	HardlinkCheckResponse,
	LibraryScanResponse,
	MeResponse,
	NotificationKindResponse,
	NotificationUrlResponse,
	SearchOptionsResponse,
	ServiceHealthResponse,
	SetupProgressResponse,
	StorageThresholdsResponse
} from '../../src/lib/sdk';
import { HealthStatus, SECRET_MASK, Service } from '../../src/lib/connections/services';
import { SeedingMode } from '../../src/lib/downloads/downloads';
import { LinkMode, MediaKind } from '../../src/lib/library/library';
import { StepOutcome, WIZARD_STEPS, WizardStep } from '../../src/lib/setup/steps';
import { ME } from './fake-data';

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

const KINDS: [string, string, string, boolean][] = [
	['REQUEST_APPROVED', 'Request approved', 'REQUESTER', false],
	['REQUEST_DECLINED', 'Request declined', 'REQUESTER', false],
	['REQUEST_AVAILABLE', 'Request available', 'REQUESTER', false],
	['ISSUE_REPLY', 'Issue reply', 'REQUESTER', false],
	['ISSUE_RESOLVED', 'Issue resolved', 'REQUESTER', false],
	['REQUEST_PENDING', 'Request waiting for approval', 'ADMIN', false],
	['ISSUE_REPORTED', 'Issue reported', 'ADMIN', false],
	['IMPORT_FAILED', 'Import failed', 'ADMIN', false],
	['DOWNLOAD_FAILED', 'Download failed', 'ADMIN', false],
	['TRANSCODE_FAILED', 'Transcode failed', 'ADMIN', false],
	['SERVICE_UNREACHABLE', 'Service unreachable', 'ADMIN', false],
	['AGENT_OFFLINE', 'Agent offline', 'ADMIN', false],
	['GRABBED', 'Release grabbed', 'ADMIN', true],
	['IMPORTED', 'File imported', 'ADMIN', true],
	['TRANSCODED', 'File transcoded', 'ADMIN', true],
	['BLOCKED_FILE_REJECTED', 'Release rejected for a blocked file', 'ADMIN', true]
];

const ADMIN_SCOPE = 'ADMIN';

export const NOTIFICATION_KINDS: NotificationKindResponse[] = KINDS.map(
	([kind, label, scope, optIn]) => ({
		kind,
		label,
		scope,
		optIn,
		default: scope === ADMIN_SCOPE && !optIn
	})
);

export const NOTIFICATION_URLS: NotificationUrlResponse[] = [
	{
		id: 'N1',
		label: 'Phone',
		maskedUrl: 'ntfy://ntfy.sh/magp…',
		kinds: NOTIFICATION_KINDS.filter((kind) => kind.default).map((kind) => kind.kind),
		createdAt: '2026-09-01T12:00:00Z',
		lastSentAt: '2026-10-11T09:00:00Z',
		lastError: ''
	},
	{
		id: 'N2',
		label: 'Discord',
		maskedUrl: 'discord://…@1234',
		kinds: [],
		createdAt: '2026-10-11T11:00:00Z',
		lastSentAt: null,
		lastError: ''
	}
];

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
