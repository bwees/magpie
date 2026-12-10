import type { Component } from 'svelte';
import ArrowDownToLine from '@lucide/svelte/icons/arrow-down-to-line';
import CircleAlert from '@lucide/svelte/icons/circle-alert';
import CircleCheck from '@lucide/svelte/icons/circle-check';
import CircleDashed from '@lucide/svelte/icons/circle-dashed';
import Clock from '@lucide/svelte/icons/clock';
import FolderInput from '@lucide/svelte/icons/folder-input';
import LoaderCircle from '@lucide/svelte/icons/loader-circle';
import Search from '@lucide/svelte/icons/search';
import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
import { StatusStage } from './status';

// Kept apart from status.ts so that code outside Svelte, such as the screen test data, can use the stages.
export const STAGE_ICONS: Record<StatusStage, Component<{ class?: string }>> = {
	[StatusStage.REQUESTED]: Clock,
	[StatusStage.SEARCHING]: Search,
	[StatusStage.DOWNLOADING]: ArrowDownToLine,
	[StatusStage.IMPORTING]: FolderInput,
	[StatusStage.PROCESSING]: LoaderCircle,
	[StatusStage.AVAILABLE]: CircleCheck,
	[StatusStage.FAILED]: TriangleAlert,
	[StatusStage.MISSING]: CircleDashed,
	[StatusStage.INCOMPLETE]: CircleAlert
};
