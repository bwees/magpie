<script lang="ts">
	import AudioLines from '@lucide/svelte/icons/audio-lines';
	import Captions from '@lucide/svelte/icons/captions';
	import Film from '@lucide/svelte/icons/film';
	import HardDrive from '@lucide/svelte/icons/hard-drive';
	import { LoadStatus } from '$lib/activity/activity-source';
	import type { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Button } from '$lib/components/ui/button';
	import { STAGE_STYLES, TONE_DOT, TONE_TEXT } from '$lib/components/status';
	import { STAGE_ICONS } from '$lib/components/status-icons';
	import type { MediaFileResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import { audioFact, qualityFact, sizeFact, subtitleFact } from './title-facts';

	/** The Title's facts and its current step. The same strip serves a movie and a series. */
	let {
		pipeline,
		files,
		profileName
	}: { pipeline: TitlePipeline; files: MediaFileResponse[]; profileName?: string } = $props();

	const subtitles = $derived(subtitleFact(pipeline.liveRows));
	const facts = $derived([
		{ label: 'Quality', icon: Film, text: qualityFact(files, profileName), tone: undefined },
		{ label: 'Size', icon: HardDrive, text: sizeFact(files), tone: undefined },
		{ label: 'Audio', icon: AudioLines, text: audioFact(files), tone: undefined },
		{ label: 'Subtitles', icon: Captions, text: subtitles.text, tone: subtitles.tone }
	]);
	const status = $derived(pipeline.titleStatus);
	const style = $derived(STAGE_STYLES[status.stage]);
	const StageIcon = $derived(STAGE_ICONS[status.stage]);
	const PERCENT_MAX = 100;
</script>

<dl
	class="grid grid-cols-2 gap-x-4 gap-y-3 border-t border-white/10 px-4 py-4 text-white sm:grid-cols-3 md:px-6 lg:grid-cols-5 lg:divide-x lg:divide-white/10"
	aria-label="Title facts"
>
	{#each facts as fact (fact.label)}
		<div class="min-w-0 lg:px-4 lg:first:pl-0">
			<dt class="flex items-center gap-1.5 text-xs text-white/70">
				<fact.icon class="size-3.5" aria-hidden="true" />{fact.label}
			</dt>
			<dd class={cn('type-row mt-1 truncate', fact.tone && TONE_TEXT[fact.tone])}>{fact.text}</dd>
		</div>
	{/each}
	<div class="col-span-2 min-w-0 sm:col-span-1 lg:px-4" data-testid="title-status">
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
					<div
						class="mt-2 h-1 overflow-hidden rounded-full bg-white/15"
						role="progressbar"
						aria-label={status.label}
						aria-valuemin={0}
						aria-valuemax={PERCENT_MAX}
						aria-valuenow={status.percent}
					>
						<div
							class={cn('h-full rounded-full', TONE_DOT[style.tone])}
							style:width="{status.percent}%"
						></div>
					</div>
				{/if}
				{#if status.detail}
					<p class="mt-1 truncate text-xs text-white/70">{status.detail}</p>
				{/if}
			{/if}
		</dd>
	</div>
</dl>
