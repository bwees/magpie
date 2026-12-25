<script lang="ts">
	import type { Component } from 'svelte';
	import ArrowDownToLine from '@lucide/svelte/icons/arrow-down-to-line';
	import Captions from '@lucide/svelte/icons/captions';
	import Clapperboard from '@lucide/svelte/icons/clapperboard';
	import FolderInput from '@lucide/svelte/icons/folder-input';
	import { speedAndTimeLeft, StepName, StepState } from '$lib/activity/steps';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import ThinProgress from '$lib/components/ThinProgress.svelte';
	import { STAGE_STYLES, StatusStage, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { STAGE_ICONS } from '$lib/components/status-icons';
	import type { MediaFileResponse, PipelineRowResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import { fileFacts } from './title-facts';
	import { stepDetails } from './title-status';

	/** The steps of one episode from top to bottom. Each step holds its own progress or message. */
	let { row, files, name }: { row: PipelineRowResponse; files: MediaFileResponse[]; name: string } =
		$props();

	const STEP_ICONS: Record<StepName, Component<{ class?: string }>> = {
		[StepName.DOWNLOAD]: ArrowDownToLine,
		[StepName.IMPORT]: FolderInput,
		[StepName.SUBTITLES]: Captions,
		[StepName.TRANSCODE]: Clapperboard
	};

	const steps = $derived(stepDetails(row));
	const latest = $derived(steps.findLast((step) => step.at));
</script>

<ol aria-label="{name} steps">
	{#each steps as step, index (step.name)}
		{@const failed = step.state === StepState.FAILED}
		{@const running = step.state === StepState.RUNNING}
		{@const Icon = failed ? STAGE_ICONS[StatusStage.FAILED] : STEP_ICONS[step.name]}
		{@const tone = STAGE_STYLES[step.stage].tone}
		{@const { percent, speedBps, secondsLeft, agentId } = row.steps[step.name]}
		<li class="flex gap-2.5">
			<div class="flex flex-col items-center">
				<span
					class={cn(
						'flex size-6.5 shrink-0 items-center justify-center rounded-full',
						TONE_SOFT[tone]
					)}
				>
					<Icon class="size-3.5" />
				</span>
				{#if index < steps.length - 1}
					<span
						class={cn(
							'min-h-2 w-px flex-1',
							step.state === StepState.DONE ? 'bg-status-done/40' : 'bg-border'
						)}
					></span>
				{/if}
			</div>
			<div class={cn('min-w-0 flex-1 pt-1', index < steps.length - 1 && 'pb-2')}>
				<p class={cn('flex justify-between', (running || step.note) && 'text-foreground')}>
					<span>{step.label}<span class="sr-only">: {step.stateLabel}</span></span>
					{#if running && percent !== null}
						<span class={cn('tabular-nums', TONE_TEXT[tone])}>{percent}%</span>
					{/if}
				</p>
				{#if running}
					<ThinProgress
						percent={percent ?? undefined}
						label="{step.label} progress for {name}"
						{tone}
						class="my-1.5"
					/>
					<p class="flex justify-between gap-3 tabular-nums">
						<span>{speedAndTimeLeft(speedBps, secondsLeft)}</span>
						<span class="truncate">{agentId}</span>
					</p>
				{:else if step.note}
					<p class={TONE_TEXT[tone]}>{step.note}</p>
				{/if}
			</div>
		</li>
	{/each}
</ol>
{#if latest?.at}
	<div class="-mx-4 mt-3 flex justify-between gap-4 border-t px-4 pt-3 text-xs">
		<span class="truncate tabular-nums">
			{files.length > 0 ? fileFacts(files, row) : row.steps.download.release}
		</span>
		<RelativeTime at={latest.at} class="shrink-0" />
	</div>
{/if}
