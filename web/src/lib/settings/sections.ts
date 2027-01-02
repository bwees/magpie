import type { Component } from 'svelte';
import Award from '@lucide/svelte/icons/award';
import Bell from '@lucide/svelte/icons/bell';
import Captions from '@lucide/svelte/icons/captions';
import Cpu from '@lucide/svelte/icons/cpu';
import DatabaseBackup from '@lucide/svelte/icons/database-backup';
import Download from '@lucide/svelte/icons/download';
import FileVideo from '@lucide/svelte/icons/file-video';
import FolderOpen from '@lucide/svelte/icons/folder-open';
import KeyRound from '@lucide/svelte/icons/key-round';
import Plug from '@lucide/svelte/icons/plug';
import Radar from '@lucide/svelte/icons/radar';
import Rss from '@lucide/svelte/icons/rss';
import UserRound from '@lucide/svelte/icons/user-round';
import Users from '@lucide/svelte/icons/users';
import { SERVICE_ORDER, SERVICES } from '$lib/connections/services';

export enum SettingsSection {
	ACCOUNT = 'account',
	NOTIFICATIONS = 'notifications',
	AUTOMATIC_SEARCH = 'automatic-search',
	INDEXERS = 'indexers',
	QUALITY = 'quality',
	DOWNLOADS = 'downloads',
	LIBRARY = 'library',
	SUBTITLES = 'subtitles',
	TRANSCODE = 'transcode',
	AGENTS = 'agents',
	CONNECTIONS = 'connections',
	USERS = 'users',
	API_KEYS = 'api-keys',
	BACKUPS = 'backups'
}

/** The sidebar headings, in sidebar order. */
export enum SectionGroup {
	YOU = 'You',
	MEDIA = 'Media',
	PROCESSING = 'Processing',
	SERVER = 'Server'
}

/** One setting that the settings search finds. */
export interface SettingSpec {
	/** The id of its element on the page. The link to the setting uses it as the hash. */
	id: string;
	label: string;
	/** Extra words that the search matches. */
	keywords?: string;
	localAdminOnly?: boolean;
}

export interface SectionSpec {
	section: SettingsSection;
	label: string;
	icon: Component;
	group: SectionGroup;
	/** Extra words that the search matches. */
	keywords?: string;
	/** Requesters see it too. */
	everyone?: boolean;
	settings: SettingSpec[];
}

export interface SectionGroupEntry {
	group: SectionGroup;
	sections: SectionSpec[];
}

export interface SettingsViewer {
	admin: boolean;
	localAdmin: boolean;
}

export interface SettingsHit {
	href: string;
	label: string;
	section: SectionSpec;
}

export const SETTINGS_BASE = '/settings';

/** The Media and Processing sections follow the path of a title through Magpie. */
export const SETTINGS_SECTIONS: SectionSpec[] = [
	{
		section: SettingsSection.ACCOUNT,
		label: 'Account',
		icon: UserRound,
		group: SectionGroup.YOU,
		everyone: true,
		settings: [
			{
				id: 'only-own-titles',
				label: 'Show only my titles',
				keywords: 'hide other people content jellyfin library'
			},
			{
				id: 'jellyfin-account',
				label: 'Jellyfin account',
				keywords: 'merge link local admin user',
				localAdminOnly: true
			},
			{
				id: 'local-password',
				label: 'Local admin password',
				keywords: 'change sign-in',
				localAdminOnly: true
			}
		]
	},
	{
		section: SettingsSection.NOTIFICATIONS,
		label: 'Notifications',
		icon: Bell,
		group: SectionGroup.YOU,
		keywords: 'destinations discord ntfy telegram email shoutrrr url events',
		everyone: true,
		settings: []
	},
	{
		section: SettingsSection.AUTOMATIC_SEARCH,
		label: 'Automatic search',
		icon: Radar,
		group: SectionGroup.MEDIA,
		keywords: 'schedules',
		settings: [
			{ id: 'search-on-add', label: 'Search when a title is added' },
			{ id: 'rss-interval', label: 'Check for new releases every', keywords: 'rss sync schedule' },
			{
				id: 'missing-sweep',
				label: 'Search for missing titles every',
				keywords: 'backlog sweep schedule'
			},
			{
				id: 'cutoff-sweep',
				label: 'Search for upgrades every',
				keywords: 'cutoff unmet sweep schedule'
			},
			{ id: 'delay', label: 'Wait for a better release', keywords: 'delay before grabbing' },
			{ id: 'settle', label: 'Wait for slow indexers', keywords: 'search settle window' }
		]
	},
	{
		section: SettingsSection.INDEXERS,
		label: 'Indexers',
		icon: Rss,
		group: SectionGroup.MEDIA,
		keywords: 'prowlarr trackers priority min minimum seeders after download seeding goal ratio',
		settings: [
			{ id: 'sync-interval', label: 'Sync from Prowlarr every' },
			{ id: 'search-timeout', label: 'Search timeout' },
			{ id: 'result-cache', label: 'Keep results for', keywords: 'result cache' }
		]
	},
	{
		section: SettingsSection.QUALITY,
		label: 'Quality',
		icon: Award,
		group: SectionGroup.MEDIA,
		settings: [
			{ id: 'presets', label: 'Presets', keywords: 'resolution 720p 1080p 2160p 4k' },
			{ id: 'default-profile', label: 'Default profile' },
			{ id: 'upgrades', label: 'Upgrades', keywords: 'replace files' },
			{ id: 'block-term', label: 'Block a term', keywords: 'word release name' },
			{ id: 'trash-sync', label: 'TRaSH Guides sync' },
			{
				id: 'profiles',
				label: 'Profiles',
				keywords:
					'cutoff allowed quality min preferred max size minimum score upgrade step propers and repacks'
			},
			{ id: 'custom-formats', label: 'Custom formats', keywords: 'score' }
		]
	},
	{
		section: SettingsSection.DOWNLOADS,
		label: 'Downloads',
		icon: Download,
		group: SectionGroup.MEDIA,
		settings: [
			{ id: 'blocked-files', label: 'Reject blocked files', keywords: 'patterns exe extension' },
			{ id: 'seeding-mode', label: 'After download', keywords: 'seeding' },
			{ id: 'seed-ratio', label: 'Ratio goal', keywords: 'seeding' },
			{ id: 'seed-days', label: 'Time goal', keywords: 'seeding' },
			{ id: 'metadata-timeout', label: 'Magnet timeout', keywords: 'metadata stuck' },
			{ id: 'stalled-limit', label: 'Stalled limit', keywords: 'stuck' }
		]
	},
	{
		section: SettingsSection.LIBRARY,
		label: 'Library',
		icon: FolderOpen,
		group: SectionGroup.MEDIA,
		settings: [
			{ id: 'root-folders', label: 'Root folders', keywords: 'path hardlink movies tv' },
			{ id: 'library-scan', label: 'Scan existing library' },
			{ id: 'rename-matched', label: 'Rename matched folders on scan' },
			{ id: 'scan-review', label: 'Review matches' },
			{ id: 'arr-import', label: 'Import from Sonarr/Radarr', keywords: 'migration' },
			{
				id: 'storage-suggestions',
				label: 'Storage suggestions',
				keywords:
					'delete never watched after not watched for unwatched finished season idle for large above disk space'
			},
			{ id: 'naming', label: 'Naming', keywords: 'file names' }
		]
	},
	{
		section: SettingsSection.SUBTITLES,
		label: 'Languages & subtitles',
		icon: Captions,
		group: SectionGroup.PROCESSING,
		keywords: 'opensubtitles',
		settings: [
			{
				id: 'wanted-languages',
				label: 'Wanted languages',
				keywords: 'audio track forced hi hearing impaired'
			},
			{ id: 'auto-sync', label: 'Auto-sync downloaded subtitles' },
			{ id: 'min-score-episode', label: 'Minimum score, episodes' },
			{ id: 'min-score-movie', label: 'Minimum score, movies' },
			{ id: 'upgrade-window', label: 'Upgrade window' },
			{ id: 'upgrade-check', label: 'Look for upgrades every' },
			{
				id: 'whisper',
				label: 'Transcribe when nothing is found',
				keywords: 'whisper'
			},
			{ id: 'whisper-model', label: 'Transcription model', keywords: 'whisper parakeet' }
		]
	},
	{
		section: SettingsSection.TRANSCODE,
		label: 'Transcoding',
		icon: FileVideo,
		group: SectionGroup.PROCESSING,
		settings: [
			{ id: 'transcode-enabled', label: 'Transcode files', keywords: 'enable' },
			{ id: 'transcode-target', label: 'Target', keywords: 'codec hevc av1' },
			{ id: 'transcode-preset', label: 'Quality preset' },
			{ id: 'max-bitrate', label: 'Max bitrate', keywords: 'cap mbps 2160p 1080p 720p sd' },
			{ id: 'skip-already-target', label: 'Skip files already in the target codec' },
			{ id: 'skip-low-bitrate', label: 'Skip sources with a low bitrate' },
			{ id: 'low-bitrate-pct', label: 'Low bitrate means below' },
			{ id: 'min-saving-pct', label: 'Minimum saving', keywords: 'smaller' },
			{ id: 'encoder-quality', label: 'Encoder quality', keywords: 'cq crf override' },
			{ id: 'backlog', label: 'Backlog', keywords: 're-scan library' }
		]
	},
	{
		section: SettingsSection.AGENTS,
		label: 'Agents',
		icon: Cpu,
		group: SectionGroup.PROCESSING,
		keywords: 'gpu',
		settings: [
			{ id: 'agent-secret', label: 'Shared secret' },
			{ id: 'add-agent', label: 'Add an agent', keywords: 'docker' },
			{ id: 'transfer-cap', label: 'Concurrent transfers' },
			{ id: 'default-slots', label: 'Default jobs per GPU', keywords: 'slots' }
		]
	},
	{
		section: SettingsSection.CONNECTIONS,
		label: 'Connections',
		icon: Plug,
		group: SectionGroup.SERVER,
		keywords: 'services url api key',
		settings: SERVICE_ORDER.map((service) => SERVICES[service]).map(({ path, label, fields }) => ({
			id: path,
			label,
			keywords: fields
				.map((field) => (field.pathMapping ? `path mapping ${field.label}` : field.label))
				.join(' ')
		}))
	},
	{
		section: SettingsSection.USERS,
		label: 'Users',
		icon: Users,
		group: SectionGroup.SERVER,
		keywords:
			"people roles permissions admin requester auto-approve movies tv view others' requests report issues manage files enabled",
		settings: [
			{
				id: 'user-defaults',
				label: 'Defaults for new users',
				keywords:
					"permissions auto-approve movies tv view others' requests report issues manage files"
			},
			{ id: 'allow-jellyfin', label: 'Allow Jellyfin sign-in', keywords: 'login' }
		]
	},
	{
		section: SettingsSection.API_KEYS,
		label: 'API keys',
		icon: KeyRound,
		group: SectionGroup.SERVER,
		keywords: 'seerr everyfin',
		settings: []
	},
	{
		section: SettingsSection.BACKUPS,
		label: 'Backups',
		icon: DatabaseBackup,
		group: SectionGroup.SERVER,
		keywords: 'database restore snapshot',
		settings: []
	}
];

export function settingsPath(section: SettingsSection): string {
	return `${SETTINGS_BASE}/${section}`;
}

export function sectionFor(pathname: string): SectionSpec | undefined {
	return SETTINGS_SECTIONS.find(
		(spec) =>
			pathname === settingsPath(spec.section) ||
			pathname.startsWith(`${settingsPath(spec.section)}/`)
	);
}

/** The sections and the settings that the viewer may change. */
export function sectionsFor(viewer: SettingsViewer): SectionSpec[] {
	return SETTINGS_SECTIONS.filter((spec) => viewer.admin || spec.everyone).map((spec) => ({
		...spec,
		settings: spec.settings.filter((setting) => viewer.localAdmin || !setting.localAdminOnly)
	}));
}

/** The sections and settings that contain every word of query, sections first. */
export function findSettings(query: string, sections: SectionSpec[]): SettingsHit[] {
	const words = query.toLowerCase().split(/\s+/).filter(Boolean);
	const matches = (...texts: (string | undefined)[]) => {
		const haystack = texts.join(' ').toLowerCase();
		return words.every((word) => haystack.includes(word));
	};
	const pages = sections
		.filter((spec) => matches(spec.label, spec.keywords))
		.map((spec) => ({ href: settingsPath(spec.section), label: spec.label, section: spec }));
	const settings = sections.flatMap((spec) =>
		spec.settings
			.filter((setting) => matches(setting.label, setting.keywords, spec.label))
			.map((setting) => ({
				href: `${settingsPath(spec.section)}#${setting.id}`,
				label: setting.label,
				section: spec
			}))
	);
	return [...pages, ...settings];
}

/** The sections under each sidebar heading. A heading with no sections is left out. */
export function sectionGroups(sections: SectionSpec[]): SectionGroupEntry[] {
	return Object.values(SectionGroup)
		.map((group) => ({ group, sections: sections.filter((spec) => spec.group === group) }))
		.filter((entry) => entry.sections.length > 0);
}
