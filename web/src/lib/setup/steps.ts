import { Service } from '$lib/connections/services';

/** The first-run steps. Mirrors the Go `identity.SetupStep` values and order. */
export enum WizardStep {
	LOCAL_ADMIN = 'LOCAL_ADMIN',
	TMDB = 'TMDB',
	QBITTORRENT = 'QBITTORRENT',
	PROWLARR = 'PROWLARR',
	JELLYFIN = 'JELLYFIN',
	LIBRARY_FOLDERS = 'LIBRARY_FOLDERS',
	QUALITY_PRESET = 'QUALITY_PRESET',
	WANTED_LANGUAGES = 'WANTED_LANGUAGES',
	OPENSUBTITLES = 'OPENSUBTITLES',
	ARR_IMPORT = 'ARR_IMPORT'
}

export enum StepKind {
	ACCOUNT = 'ACCOUNT',
	CONNECTION = 'CONNECTION',
	LIBRARY_FOLDERS = 'LIBRARY_FOLDERS',
	QUALITY_PRESET = 'QUALITY_PRESET',
	LANGUAGES = 'LANGUAGES',
	ARR_IMPORT = 'ARR_IMPORT'
}

/** Mirrors the Go `identity.StepOutcome` values. */
export enum StepOutcome {
	PENDING = 'PENDING',
	DONE = 'DONE',
	SKIPPED = 'SKIPPED'
}

export interface StepSpec {
	step: WizardStep;
	label: string;
	description: string;
	kind: StepKind;
	/** Magpie cannot work without it, so it has no Skip. The server checks this too. */
	required: boolean;
	service?: Service;
}

export const WIZARD_STEPS: StepSpec[] = [
	{
		step: WizardStep.LOCAL_ADMIN,
		label: 'Local admin',
		description: 'The admin account that always works, even when Jellyfin is down.',
		kind: StepKind.ACCOUNT,
		required: true
	},
	{
		step: WizardStep.TMDB,
		label: 'TMDB key',
		description: 'Magpie looks up titles on TMDB.',
		kind: StepKind.CONNECTION,
		required: true,
		service: Service.TMDB
	},
	{
		step: WizardStep.QBITTORRENT,
		label: 'qBittorrent',
		description: 'Where downloads run. Magpie creates its own category.',
		kind: StepKind.CONNECTION,
		required: true,
		service: Service.QBITTORRENT
	},
	{
		step: WizardStep.PROWLARR,
		label: 'Prowlarr',
		description: 'Your indexers come from Prowlarr.',
		kind: StepKind.CONNECTION,
		required: false,
		service: Service.PROWLARR
	},
	{
		step: WizardStep.JELLYFIN,
		label: 'Jellyfin',
		description: 'Your users sign in with Jellyfin, and Jellyfin serves the library.',
		kind: StepKind.CONNECTION,
		required: false,
		service: Service.JELLYFIN
	},
	{
		step: WizardStep.LIBRARY_FOLDERS,
		label: 'Library folders',
		description:
			'The folders Magpie imports into. Add one for movies and one for TV. Magpie cannot import without them.',
		kind: StepKind.LIBRARY_FOLDERS,
		required: true
	},
	{
		step: WizardStep.QUALITY_PRESET,
		label: 'Quality preset',
		description: 'The default quality for new requests: 720p, 1080p or 2160p.',
		kind: StepKind.QUALITY_PRESET,
		required: false
	},
	{
		step: WizardStep.WANTED_LANGUAGES,
		label: 'Wanted languages',
		description:
			'Subtitles are found for these languages, and transcodes keep their audio and subtitle tracks. The first is most wanted.',
		kind: StepKind.LANGUAGES,
		required: false
	},
	{
		step: WizardStep.OPENSUBTITLES,
		label: 'OpenSubtitles',
		description: 'Your OpenSubtitles.com login for subtitle downloads.',
		kind: StepKind.CONNECTION,
		required: false,
		service: Service.OPENSUBTITLES
	},
	{
		step: WizardStep.ARR_IMPORT,
		label: 'Import from Sonarr/Radarr',
		description: 'Bring over your existing library and history. Optional.',
		kind: StepKind.ARR_IMPORT,
		required: false
	}
];
