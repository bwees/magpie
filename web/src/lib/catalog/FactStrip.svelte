<script lang="ts">
	import AudioLines from '@lucide/svelte/icons/audio-lines';
	import Captions from '@lucide/svelte/icons/captions';
	import Film from '@lucide/svelte/icons/film';
	import HardDrive from '@lucide/svelte/icons/hard-drive';
	import { LoadStatus } from '$lib/load-status';
	import type { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Button } from '$lib/components/ui/button';
	import { STAGE_STYLES, StatusStage, TONE_TEXT } from '$lib/components/status';
	import ThinProgress from '$lib/components/ThinProgress.svelte';
	import { STAGE_ICONS } from '$lib/components/status-icons';
	import type { MediaFileResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import { NO_FACT, audioFact, qualityFact, sizeFact, subtitleFact } from './title-facts';

	/** The Title's facts and its current step. A fact that is not known yet is absent. */
	let {
		pipeline,
		files,
		reported
	}: {
		pipeline: TitlePipeline;
		files: MediaFileResponse[];
		/** The failure shows in the problem banner, so the strip does not repeat it. */
		reported: boolean;
	} = $props();

	const REPORTED_STAGES = [StatusStage.FAILED, StatusStage.SEARCHING];

	const subtitles = $derived(subtitleFact(pipeline.liveRows));
	const facts = $derived(
		[
			{ label: 'Quality', icon: Film, text: qualityFact(files), tone: undefined },
			{ label: 'Size', icon: HardDrive, text: sizeFact(files), tone: undefined },
			{ label: 'Audio', icon: AudioLines, text: audioFact(files), tone: undefined },
			{ label: 'Subtitles', icon: Captions, text: subtitles.text, tone: subtitles.tone }
		].filter((fact) => fact.text !== NO_FACT)
	);
	const status = $derived(pipeline.titleStatus);
	const style = $derived(STAGE_STYLES[status.stage]);
	const showsStatus = $derived(!(reported && REPORTED_STAGES.includes(status.stage)));
	const StageIcon = $derived(STAGE_ICONS[status.stage]);
</script>

{#if facts.length > 0 || showsStatus}
	<dl
		class="flex flex-wrap gap-x-4 gap-y-2 border-t border-white/10 px-4 py-3 text-white md:px-6 md:py-4 lg:gap-x-0 lg:divide-x lg:divide-white/10"
		aria-label="Title facts"
	>
		{#each facts as fact (fact.label)}
			<div class="flex min-w-0 items-center gap-1.5 md:block md:min-w-32 lg:px-6 lg:first:pl-0">
				<dt class="flex items-center gap-1.5 text-xs text-white/70">
					<fact.icon class="size-3.5" aria-hidden="true" /><span class="sr-only md:not-sr-only"
						>{fact.label}</span
					>
				</dt>
				<dd class={cn('type-row truncate md:mt-1', fact.tone && TONE_TEXT[fact.tone])}>
					{fact.text}
				</dd>
			</div>
		{/each}
		{#if showsStatus}
			<div class="w-full min-w-0 md:w-56 lg:px-6 lg:first:pl-0" data-testid="title-status">
				<dt class="sr-only">Status</dt>
				<dd>
					{#if pipeline.block.status === LoadStatus.LOADING}
						<Skeleton class="h-4 w-32 bg-white/20" />
					{:else if pipeline.block.status === LoadStatus.ERROR}
						<p class="type-row text-status-action">Status unavailable</p>
						<p class="flex items-center gap-2 text-xs text-white/70">
							{pipeline.block.error}
							<Button size="xs" variant="outline" onclick={() => pipeline.load()}>Retry</Button>
						</p>
					{:else}
						<p class={cn('type-row flex items-center gap-1.5', TONE_TEXT[style.tone])}>
							<StageIcon class={cn('size-3.5', style.running && 'motion-safe:animate-spin')} />
							{status.label}
						</p>
						{#if status.percent !== null}
							<ThinProgress
								class="mt-2 bg-white/15"
								percent={status.percent}
								label={status.label}
								tone={style.tone}
							/>
						{/if}
						{#if status.detail}
							<p class="mt-1 truncate text-xs text-white/70">{status.detail}</p>
						{/if}
					{/if}
				</dd>
			</div>
		{/if}
	</dl>
{/if}
