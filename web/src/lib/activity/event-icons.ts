import type { Component } from 'svelte';
import Captions from '@lucide/svelte/icons/captions';
import CircleCheck from '@lucide/svelte/icons/circle-check';
import Clapperboard from '@lucide/svelte/icons/clapperboard';
import Cpu from '@lucide/svelte/icons/cpu';
import Download from '@lucide/svelte/icons/download';
import FileVideo from '@lucide/svelte/icons/file-video-camera';
import Inbox from '@lucide/svelte/icons/inbox';
import MessageSquareWarning from '@lucide/svelte/icons/message-square-warning';
import Search from '@lucide/svelte/icons/search';
import Server from '@lucide/svelte/icons/server';
import { StatusTone } from '$lib/components/status';
import { EventCategory } from './event-kinds';

export const CATEGORY_ICONS: Record<EventCategory, Component<{ class?: string }>> = {
	[EventCategory.CATALOG]: Clapperboard,
	[EventCategory.SEARCH]: Search,
	[EventCategory.DOWNLOAD]: Download,
	[EventCategory.IMPORT]: FileVideo,
	[EventCategory.AVAILABLE]: CircleCheck,
	[EventCategory.SUBTITLES]: Captions,
	[EventCategory.TRANSCODE]: Cpu,
	[EventCategory.REQUEST]: Inbox,
	[EventCategory.ISSUE]: MessageSquareWarning,
	[EventCategory.SYSTEM]: Server
};

/** The log is never red. Green is for "available" only. The rest is grey. */
export function categoryTone(category: EventCategory): StatusTone {
	return category === EventCategory.AVAILABLE ? StatusTone.DONE : StatusTone.INFO;
}
