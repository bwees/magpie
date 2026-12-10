/** One colour, one meaning, on every page. Each feature maps its own states to one tone. */
export enum StatusTone {
	/** Red: needs action now, or failed. */
	ACTION = 'ACTION',
	/** Amber: waiting or pending, no action yet. */
	WAITING = 'WAITING',
	/** Blue: downloading or importing. Not watchable yet. */
	ACQUIRING = 'ACQUIRING',
	/** Teal: watchable, and work after the import still runs. */
	PROCESSING = 'PROCESSING',
	/** Green: done or available. */
	DONE = 'DONE',
	/** Grey: information, missing or idle. */
	INFO = 'INFO'
}

/** A soft tint with coloured text, for badges and status icons. */
export const TONE_SOFT: Record<StatusTone, string> = {
	[StatusTone.ACTION]: 'bg-status-action/15 text-status-action',
	[StatusTone.WAITING]: 'bg-status-waiting/15 text-status-waiting',
	[StatusTone.ACQUIRING]: 'bg-status-acquiring/15 text-status-acquiring',
	[StatusTone.PROCESSING]: 'bg-status-processing/15 text-status-processing',
	[StatusTone.DONE]: 'bg-status-done/15 text-status-done',
	[StatusTone.INFO]: 'bg-status-info/15 text-status-info'
};

export const TONE_TEXT: Record<StatusTone, string> = {
	[StatusTone.ACTION]: 'text-status-action',
	[StatusTone.WAITING]: 'text-status-waiting',
	[StatusTone.ACQUIRING]: 'text-status-acquiring',
	[StatusTone.PROCESSING]: 'text-status-processing',
	[StatusTone.DONE]: 'text-status-done',
	[StatusTone.INFO]: 'text-status-info'
};

export const TONE_DOT: Record<StatusTone, string> = {
	[StatusTone.ACTION]: 'bg-status-action',
	[StatusTone.WAITING]: 'bg-status-waiting',
	[StatusTone.ACQUIRING]: 'bg-status-acquiring',
	[StatusTone.PROCESSING]: 'bg-status-processing',
	[StatusTone.DONE]: 'bg-status-done',
	[StatusTone.INFO]: 'bg-status-info'
};

/** The stages a status icon shows. A feature maps its own states to these. */
export enum StatusStage {
	REQUESTED = 'REQUESTED',
	SEARCHING = 'SEARCHING',
	DOWNLOADING = 'DOWNLOADING',
	IMPORTING = 'IMPORTING',
	/** Subtitles or transcode after the import. */
	PROCESSING = 'PROCESSING',
	AVAILABLE = 'AVAILABLE',
	FAILED = 'FAILED',
	/** Missing, or waiting for a slot. */
	MISSING = 'MISSING',
	/** Some of the wanted items are missing, such as episodes of a series. */
	INCOMPLETE = 'INCOMPLETE'
}

export interface StageStyle {
	tone: StatusTone;
	label: string;
	/** The icon turns while the stage runs, unless the user asks for reduced motion. */
	running: boolean;
}

export const STAGE_STYLES: Record<StatusStage, StageStyle> = {
	[StatusStage.REQUESTED]: {
		tone: StatusTone.WAITING,
		label: 'Requested',
		running: false
	},
	[StatusStage.SEARCHING]: {
		tone: StatusTone.WAITING,
		label: 'Searching',
		running: false
	},
	[StatusStage.DOWNLOADING]: {
		tone: StatusTone.ACQUIRING,
		label: 'Downloading',
		running: false
	},
	[StatusStage.IMPORTING]: {
		tone: StatusTone.ACQUIRING,
		label: 'Importing',
		running: false
	},
	[StatusStage.PROCESSING]: {
		tone: StatusTone.PROCESSING,
		label: 'Processing',
		running: true
	},
	[StatusStage.AVAILABLE]: {
		tone: StatusTone.DONE,
		label: 'Available',
		running: false
	},
	[StatusStage.FAILED]: {
		tone: StatusTone.ACTION,
		label: 'Failed',
		running: false
	},
	[StatusStage.MISSING]: {
		tone: StatusTone.INFO,
		label: 'Missing',
		running: false
	},
	[StatusStage.INCOMPLETE]: {
		tone: StatusTone.WAITING,
		label: 'Incomplete',
		running: false
	}
};

export enum StatusSize {
	/** 24 px, and 20 px on phones. */
	DEFAULT = 'DEFAULT',
	/** 20 px everywhere, for dense rows. */
	SMALL = 'SMALL'
}

export const ICON_SIZE_CLASSES: Record<StatusSize, string> = {
	[StatusSize.DEFAULT]: 'size-5 sm:size-6',
	[StatusSize.SMALL]: 'size-5'
};

export const GLYPH_SIZE_CLASSES: Record<StatusSize, string> = {
	[StatusSize.DEFAULT]: 'size-3 sm:size-3.5',
	[StatusSize.SMALL]: 'size-3'
};
