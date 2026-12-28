export enum SettingsSection {
	GENERAL = 'general',
	CONNECTIONS = 'connections',
	LIBRARY = 'library',
	QUALITY = 'quality',
	INDEXERS = 'indexers',
	DOWNLOADS = 'downloads',
	SUBTITLES = 'subtitles',
	TRANSCODE = 'transcode',
	AGENTS = 'agents',
	USERS = 'users',
	NOTIFICATIONS = 'notifications'
}

/** The sidebar headings, in sidebar order. */
export enum SectionGroup {
	SERVICES = 'Services',
	ACQUISITION = 'Getting media',
	PROCESSING = 'Processing',
	SYSTEM = 'People and system'
}

export interface SectionSpec {
	section: SettingsSection;
	label: string;
	/** One line under the page title. */
	intro: string;
	group: SectionGroup;
	/** Extra words the "Search settings…" box matches. */
	keywords: string;
}

export interface SectionGroupEntry {
	group: SectionGroup;
	sections: SectionSpec[];
}

export const SETTINGS_BASE = '/settings';

export const SETTINGS_SECTIONS: SectionSpec[] = [
	{
		section: SettingsSection.CONNECTIONS,
		label: 'Connections',
		intro: 'The apps Magpie talks to. Test each one after a change.',
		group: SectionGroup.SERVICES,
		keywords: 'tmdb qbittorrent prowlarr jellyfin opensubtitles api key url'
	},
	{
		section: SettingsSection.INDEXERS,
		label: 'Indexers',
		intro: 'Indexers come from Prowlarr. Tune their order and seeding here.',
		group: SectionGroup.SERVICES,
		keywords: 'prowlarr priority seeding'
	},
	{
		section: SettingsSection.QUALITY,
		label: 'Quality',
		intro: 'What a good release looks like.',
		group: SectionGroup.ACQUISITION,
		keywords: 'profiles custom formats trash cutoff delay'
	},
	{
		section: SettingsSection.DOWNLOADS,
		label: 'Downloads',
		intro: 'What Magpie checks before a download, and what it does after.',
		group: SectionGroup.ACQUISITION,
		keywords: 'blocked files patterns metadata stalled seeding goal search on add'
	},
	{
		section: SettingsSection.LIBRARY,
		label: 'Library',
		intro: 'Where imports go, and how Magpie finds files that are already there.',
		group: SectionGroup.ACQUISITION,
		keywords: 'root folders hardlink scan'
	},
	{
		section: SettingsSection.SUBTITLES,
		label: 'Subtitles',
		intro: 'Which subtitles Magpie finds, syncs and makes.',
		group: SectionGroup.PROCESSING,
		keywords: 'languages opensubtitles whisper sync'
	},
	{
		section: SettingsSection.TRANSCODE,
		label: 'Transcode',
		intro: 'The format every file is converted to.',
		group: SectionGroup.PROCESSING,
		keywords: 'hevc av1 preset bitrate cap skip backlog'
	},
	{
		section: SettingsSection.AGENTS,
		label: 'Agents',
		intro: 'The machines that transcode and transcribe for Magpie.',
		group: SectionGroup.PROCESSING,
		keywords: 'shared secret transfer gpu slots'
	},
	{
		section: SettingsSection.USERS,
		label: 'Users',
		intro: 'Who can sign in, and what each person may do.',
		group: SectionGroup.SYSTEM,
		keywords: 'roles auto-approve jellyfin'
	},
	{
		section: SettingsSection.NOTIFICATIONS,
		label: 'Notifications',
		intro: 'Send your notifications to Discord, ntfy, Telegram, email and more.',
		group: SectionGroup.SYSTEM,
		keywords: 'discord ntfy telegram shoutrrr url events'
	},
	{
		section: SettingsSection.GENERAL,
		label: 'General',
		intro: 'The local admin, API keys, backups, schedules and imports.',
		group: SectionGroup.SYSTEM,
		keywords:
			'admin password api key seerr everyfin backups restore schedules rss backlog sweep import sonarr radarr'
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

/** Requesters see only their own notification settings. */
export function sectionsFor(admin: boolean): SectionSpec[] {
	return admin
		? SETTINGS_SECTIONS
		: SETTINGS_SECTIONS.filter((spec) => spec.section === SettingsSection.NOTIFICATIONS);
}

/** Sections whose name or keywords contain every word of query, in catalogue order. */
export function filterSections(query: string, sections = SETTINGS_SECTIONS): SectionSpec[] {
	const words = query.toLowerCase().split(/\s+/).filter(Boolean);
	return sections.filter((spec) => {
		const haystack = `${spec.label} ${spec.keywords}`.toLowerCase();
		return words.every((word) => haystack.includes(word));
	});
}

/** The sections under each sidebar heading. A heading with no sections is left out. */
export function sectionGroups(sections: SectionSpec[]): SectionGroupEntry[] {
	return Object.values(SectionGroup)
		.map((group) => ({ group, sections: sections.filter((spec) => spec.group === group) }))
		.filter((entry) => entry.sections.length > 0);
}

/** One section needs no list and no search: the page title is enough. */
export function showsSectionNav(sections: SectionSpec[]): boolean {
	return sections.length > 1;
}
