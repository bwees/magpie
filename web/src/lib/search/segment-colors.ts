import { HIDDEN_SEGMENT } from './release-filter.svelte';

const SEGMENT_CLASS: Record<string, string> = {
	'4K': 'bg-violet-500',
	'1080p': 'bg-sky-500',
	'720p': 'bg-teal-500',
	'576p': 'bg-amber-500',
	'480p': 'bg-amber-500',
	[HIDDEN_SEGMENT]: 'bg-muted-foreground/40'
};
const OTHER_SEGMENT_CLASS = 'bg-rose-500';

/** A fixed color per resolution, so a segment keeps its color while results arrive. */
export function segmentClass(key: string): string {
	return SEGMENT_CLASS[key] ?? OTHER_SEGMENT_CLASS;
}
