import type {
	ConnectionsResponse,
	ServiceHealthResponse,
	UpdateConnectionsRequest
} from '$lib/sdk';

/** Mirrors the Go `platformapi.Service` values. */
export enum Service {
	TMDB = 'TMDB',
	QBITTORRENT = 'QBITTORRENT',
	PROWLARR = 'PROWLARR',
	JELLYFIN = 'JELLYFIN',
	OPENSUBTITLES = 'OPENSUBTITLES'
}

/** Mirrors the Go `health.Status` values. */
export enum HealthStatus {
	UNKNOWN = 'UNKNOWN',
	HEALTHY = 'HEALTHY',
	UNHEALTHY = 'UNHEALTHY',
	NOT_CONFIGURED = 'NOT_CONFIGURED'
}

/** The server sends this in place of a stored secret; sending it back keeps the secret. */
export const SECRET_MASK = '••••••••';

export const SERVICE_HEALTH_CHANGED = 'platform.ServiceHealthChanged';

export enum FieldKey {
	URL = 'url',
	API_KEY = 'apiKey',
	CATEGORY = 'category',
	USERNAME = 'username',
	PASSWORD = 'password',
	REMOTE_PATH = 'remotePath',
	LOCAL_PATH = 'localPath'
}

export interface FieldSpec {
	key: FieldKey;
	label: string;
	placeholder: string;
	secret: boolean;
	/** One line under the input: where to find the value. */
	help?: string;
	/** The field goes in the "Path mapping" block. */
	pathMapping?: boolean;
}

type ConnectionKey = keyof UpdateConnectionsRequest & keyof ConnectionsResponse;

export interface ServiceSpec {
	service: Service;
	label: string;
	description: string;
	/** The body and response field that holds this service's config. */
	key: ConnectionKey;
	/** The `{service}` segment of the test route. */
	path: string;
	fields: FieldSpec[];
}

export type FieldValues = Partial<Record<FieldKey, string>>;

const DEFAULT_PORTS = {
	QBITTORRENT: 8080,
	PROWLARR: 9696,
	JELLYFIN: 8096
} as const;

const URL_FIELD = (host: string, port: number): FieldSpec => ({
	key: FieldKey.URL,
	label: 'URL',
	placeholder: `http://${host}:${port}`,
	secret: false,
	help: `Start with http:// and add the port, usually ${port}.`
});
const API_KEY_FIELD = (help: string): FieldSpec => ({
	key: FieldKey.API_KEY,
	label: 'API key',
	placeholder: 'Paste the API key',
	secret: true,
	help
});

export const SERVICES: Record<Service, ServiceSpec> = {
	[Service.TMDB]: {
		service: Service.TMDB,
		label: 'TMDB',
		description: 'Titles, artwork and release dates. The API key is free.',
		key: 'tmdb',
		path: 'tmdb',
		fields: [API_KEY_FIELD('Find it on themoviedb.org → Settings → API → API Key.')]
	},
	[Service.QBITTORRENT]: {
		service: Service.QBITTORRENT,
		label: 'qBittorrent',
		description: 'Downloads torrents. Needs qBittorrent 5.2 or newer.',
		key: 'qbittorrent',
		path: 'qbittorrent',
		fields: [
			URL_FIELD('qbittorrent', DEFAULT_PORTS.QBITTORRENT),
			API_KEY_FIELD('Find it in qBittorrent → Options → WebUI → API key.'),
			{
				key: FieldKey.CATEGORY,
				label: 'Category',
				placeholder: 'magpie',
				secret: false,
				help: 'Magpie touches only the torrents in this category.'
			},
			{
				key: FieldKey.REMOTE_PATH,
				label: 'qBittorrent sees',
				placeholder: '/data/torrents',
				secret: false,
				pathMapping: true
			},
			{
				key: FieldKey.LOCAL_PATH,
				label: 'Magpie sees',
				placeholder: '/downloads',
				secret: false,
				pathMapping: true
			}
		]
	},
	[Service.PROWLARR]: {
		service: Service.PROWLARR,
		label: 'Prowlarr',
		description: 'Lists your indexers. Magpie searches each one through Prowlarr.',
		key: 'prowlarr',
		path: 'prowlarr',
		fields: [
			URL_FIELD('prowlarr', DEFAULT_PORTS.PROWLARR),
			API_KEY_FIELD('Find it in Prowlarr → Settings → General → API Key.')
		]
	},
	[Service.JELLYFIN]: {
		service: Service.JELLYFIN,
		label: 'Jellyfin',
		description: 'Sign-in for your users and library refreshes. Needs Jellyfin 12.',
		key: 'jellyfin',
		path: 'jellyfin',
		fields: [
			URL_FIELD('jellyfin', DEFAULT_PORTS.JELLYFIN),
			API_KEY_FIELD('Make one in Jellyfin → Dashboard → API Keys → New.')
		]
	},
	[Service.OPENSUBTITLES]: {
		service: Service.OPENSUBTITLES,
		label: 'OpenSubtitles',
		description: 'Your OpenSubtitles.com login, for subtitle downloads. Optional.',
		key: 'openSubtitles',
		path: 'opensubtitles',
		fields: [
			{
				key: FieldKey.USERNAME,
				label: 'Username',
				placeholder: 'Username',
				secret: false,
				help: 'Your username, not your email address.'
			},
			{ key: FieldKey.PASSWORD, label: 'Password', placeholder: 'Password', secret: true }
		]
	}
};

export const SERVICE_ORDER: Service[] = [
	Service.TMDB,
	Service.QBITTORRENT,
	Service.PROWLARR,
	Service.JELLYFIN,
	Service.OPENSUBTITLES
];

export function storedValues(spec: ServiceSpec, connections: ConnectionsResponse): FieldValues {
	return { ...connections[spec.key] } as FieldValues;
}

/** The PUT body that changes only this service. */
export function updateFor(spec: ServiceSpec, values: FieldValues): UpdateConnectionsRequest {
	return { [spec.key]: values } as UpdateConnectionsRequest;
}

export function unknownHealth(service: Service): ServiceHealthResponse {
	return { service, status: HealthStatus.UNKNOWN, version: '', detail: '', error: '' };
}

/** The toast line for a passing test: detected version, then what the probe found. */
export function testSummary(health: ServiceHealthResponse): string {
	return [health.version && `Version ${health.version}`, health.detail].filter(Boolean).join(' · ');
}
