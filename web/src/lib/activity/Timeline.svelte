<script lang="ts">
	import { untrack } from 'svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatClockTime, formatFullDate, formatRelative } from '$lib/format';
	import { getLive } from '$lib/live/live-client.svelte';
	import { cn } from '$lib/utils';
	import { LoadStatus, SDK_SOURCE, type ActivitySource } from './activity-source';
	import { CATEGORY_ICONS, categoryTone } from './event-icons';
	import { Severity } from './pipeline';
	import { episodeScope, type EpisodeCode } from './run-log';
	import { TitleTimeline } from './title-timeline.svelte';

	const SKELETON_ROWS = 4;

	/**
	 * One vertical line with small icons, grouped by run. Milestones show first. Admins can switch to
	 * every step; requesters get milestones only from the server.
	 */
	let {
		titleId,
		source = SDK_SOURCE,
		codeOf,
		canShowSteps = true,
		class: className
	}: {
		titleId: string;
		source?: ActivitySource;
		/** Finds an episode's numbers, for "S02E01–E03". */
		codeOf?: (id: string) => EpisodeCode | undefined;
		canShowSteps?: boolean;
		class?: string;
	} = $props();

	const live = getLive();
	const timeline = $derived(new TitleTimeline(titleId, source));

	$effect(() => {
		const current = timeline;
		return untrack(() => {
			void current.load();
			return current.connect(live);
		});
	});
</script>

<section class={cn('flex flex-col gap-3', className)} aria-label="Timeline">
	{#if canShowSteps}
		<div class="flex gap-1" role="group" aria-label="Timeline detail">
			<Button
				size="sm"
				variant={timeline.allSteps ? 'ghost' : 'secondary'}
				aria-pressed={!timeline.allSteps}
				onclick={() => timeline.showAllSteps(false)}
			>
				Milestones
			</Button>
			<Button
				size="sm"
				variant={timeline.allSteps ? 'secondary' : 'ghost'}
				aria-pressed={timeline.allSteps}
				onclick={() => timeline.showAllSteps(true)}
			>
				All steps
			</Button>
		</div>
	{/if}

	{#if timeline.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading the timeline">
			{#each { length: SKELETON_ROWS }, index (index)}
				<Skeleton class="h-10 w-full rounded-lg" />
			{/each}
		</div>
	{:else if timeline.status === LoadStatus.ERROR}
		<LoadError what="the timeline" detail={timeline.error} onRetry={() => timeline.retry()} />
	{:else if timeline.runs.length === 0}
		<p class="type-meta">Nothing has happened yet.</p>
	{:else}
		<ol class="flex flex-col gap-4">
			{#each timeline.shownRuns as run (run.key)}
				{@const scope = episodeScope(run.episodes, codeOf)}
				<li>
					<div class="type-meta mb-1.5 flex items-baseline gap-2 font-medium">
						{#if scope}<span class="text-foreground">{scope}</span>{/if}
						<time datetime={run.newest} title={formatFullDate(run.newest)}>
							{formatRelative(run.newest)}
						</time>
					</div>
					<ol class="relative flex flex-col gap-2 border-l pl-4">
						{#each timeline.lines(run) as line (line.key)}
							{@const Icon = CATEGORY_ICONS[line.category]}
							{@const tone =
								line.severity === Severity.INFO ? categoryTone(line.category) : StatusTone.WAITING}
							<li class="relative">
								<span
									class={cn(
										'absolute top-0.5 -left-[1.6rem] flex size-5 items-center justify-center rounded-full ring-4 ring-background',
										TONE_SOFT[tone]
									)}
									aria-hidden="true"
								>
									<Icon class="size-3" />
								</span>
								<div class="flex items-baseline justify-between gap-3">
									<span class={cn('text-sm', line.milestone && 'font-medium')}>
										{line.text}{line.count > 1 ? ` ×${line.count}` : ''}
										{#if line.count > 1 && line.episodes.length > 0}
											<span class="type-meta">· {episodeScope(line.episodes, codeOf)}</span>
										{/if}
									</span>
									<time class="type-meta shrink-0 tabular-nums" datetime={line.at}>
										{formatClockTime(line.at)}
									</time>
								</div>
								{#if line.detail}
									<p class="font-mono text-xs break-all whitespace-pre-line text-muted-foreground">
										{line.detail}
									</p>
								{/if}
							</li>
						{/each}
					</ol>
				</li>
			{/each}
		</ol>
		{#if timeline.moreError}
			<p class="text-sm text-destructive" role="alert">{timeline.moreError}</p>
		{/if}
		{#if timeline.canExpand}
			<Button variant="ghost" size="sm" onclick={() => timeline.expand()}>Show more</Button>
		{:else if timeline.canLoadMore}
			<Button
				variant="ghost"
				size="sm"
				disabled={timeline.loadingMore}
				onclick={() => timeline.loadMore()}
			>
				{timeline.loadingMore ? 'Loading…' : 'Show older'}
			</Button>
		{/if}
	{/if}
</section>
