<script lang="ts">
	import { onMount } from 'svelte';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import LoadState from '$lib/components/LoadState.svelte';
	import ThinProgress from '$lib/components/ThinProgress.svelte';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import type { LivePipeline } from '$lib/activity/live-pipeline.svelte';
	import type { LiveTitle } from '$lib/activity/live-now';
	import { ImageWidth, sizedImage, titlePath } from '$lib/catalog/images';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import type { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import { getLive, LiveStatus } from '$lib/live/live-client.svelte';
	import { Route } from '$lib/navigation/nav';
	import { cn } from '$lib/utils';

	let { pipeline, directory }: { pipeline: LivePipeline; directory: TitleDirectory } = $props();

	const SKELETON_ROWS = 2;
	/** Rows shown on Home. The header counts every title, and Activity has the rest. */
	const SHOWN_TITLES = 3;
	const UNKNOWN_TITLE = 'Unknown title';
	const DETAIL_SEPARATOR = ' · ';

	const live = getLive();
	const titles = $derived(pipeline.titles);
	const shown = $derived(titles.slice(0, SHOWN_TITLES));
	const hidden = $derived(titles.length - shown.length);
	const stale = $derived(titles.some((title) => title.stale));

	$effect(() => {
		void directory.ensure(titles.map((title) => title.titleId));
	});

	onMount(() => pipeline.followConnection(() => live.status === LiveStatus.OPEN));

	function name(title: LiveTitle): string {
		return directory.get(title.titleId)?.name ?? UNKNOWN_TITLE;
	}

	function stepText(title: LiveTitle): string {
		return title.percent === null
			? title.step
			: [title.step, `${title.percent}%`].join(DETAIL_SEPARATOR);
	}
</script>

<section aria-labelledby="in-progress" class="min-w-0">
	<div class="mb-2 flex flex-wrap items-center justify-between gap-x-2">
		<div class="flex items-center gap-2">
			<h2 id="in-progress" class="type-section">In progress</h2>
			{#if titles.length > 0}
				<Badge variant="secondary" class={cn('tabular-nums', TONE_SOFT[StatusTone.PROCESSING])}>
					{titles.length} active
				</Badge>
			{/if}
		</div>
		<Button href={Route.ACTIVITY} variant="ghost" size="sm" class="-mr-2 text-muted-foreground">
			Activity
			<ChevronRight />
		</Button>
	</div>
	{#if stale}
		<p class={cn('mb-2 text-xs', TONE_TEXT[StatusTone.WAITING])} role="status">
			Live updates paused. These are the last known values.
		</p>
	{/if}
	<LoadState
		block={pipeline.block}
		what="running work"
		empty="Nothing is running."
		onRetry={() => pipeline.load()}
	>
		{#snippet skeleton()}
			<div class="flex flex-col gap-2">
				{#each { length: SKELETON_ROWS }, i (i)}
					<Skeleton class="h-14 w-full rounded-xl" />
				{/each}
			</div>
		{/snippet}
		<ul class="divide-y overflow-hidden rounded-xl border bg-card">
			{#each shown as title (title.titleId)}
				{@const poster = directory.get(title.titleId)?.images.poster}
				<li>
					<a
						href={titlePath(title.titleId)}
						class="flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-muted/50"
					>
						<PosterImage src={sizedImage(poster, ImageWidth.THUMB)} alt="" class="w-7 shrink-0" />
						<div class="min-w-0 flex-1">
							<div class="flex items-start justify-between gap-x-2">
								<span class="flex min-w-0 items-center gap-2">
									<span class="type-row truncate">{name(title)}</span>
									{#if title.active > 1}
										<Badge variant="secondary" class="shrink-0 tabular-nums">
											{title.active} active
										</Badge>
									{/if}
								</span>
								<span class={cn('shrink-0 text-xs tabular-nums', TONE_TEXT[title.tone])}>
									{stepText(title)}
								</span>
							</div>
							{#if title.detail}
								<p class={cn('type-meta truncate', title.failed && TONE_TEXT[StatusTone.ACTION])}>
									{title.detail}
								</p>
							{/if}
							{#if title.running}
								<ThinProgress
									percent={title.percent ?? undefined}
									tone={title.tone}
									label={`${title.step} progress for ${name(title)}`}
									class="mt-1.5"
								/>
							{/if}
						</div>
					</a>
				</li>
			{/each}
		</ul>
		{#if hidden > 0}
			<a href={Route.ACTIVITY} class="type-meta mt-2 block hover:underline">
				{hidden} more in Activity
			</a>
		{/if}
	</LoadState>
</section>
