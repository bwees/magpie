import type { Component } from 'svelte';
import Captions from '@lucide/svelte/icons/captions';
import Cpu from '@lucide/svelte/icons/cpu';
import FileWarning from '@lucide/svelte/icons/file-warning';
import Inbox from '@lucide/svelte/icons/inbox';
import MessageSquareWarning from '@lucide/svelte/icons/message-square-warning';
import SearchX from '@lucide/svelte/icons/search-x';
import ServerOff from '@lucide/svelte/icons/server-off';
import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
import { AttentionKind } from './attention';

/** The kind icon of a row. Its tint comes from the tier. */
export const KIND_ICONS: Record<string, Component<{ class?: string }>> = {
	[AttentionKind.REQUEST_PENDING]: Inbox,
	[AttentionKind.ISSUE_OPEN]: MessageSquareWarning,
	[AttentionKind.PIPELINE_FAILED]: SearchX,
	[AttentionKind.AGENT_OFFLINE]: ServerOff,
	[AttentionKind.SERVICE_DOWN]: ServerOff,
	[AttentionKind.TRANSCODE_FAILED]: Cpu,
	[AttentionKind.IMPORT_STOPPED]: FileWarning,
	[AttentionKind.GPU_JOB_FAILED]: Captions
};

export const DEFAULT_KIND_ICON = TriangleAlert;
