<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from './activity-source';
	import { RECENT_RUNS, type ActivityBoard } from './activity-board.svelte';
	import { HISTORY_PATH } from './activity-links';
	import RunRow from './RunRow.svelte';

	/** The quiet log: one row per title run. Problems are in "Needs you", so nothing here is red. */
	let { board }: { board: ActivityBoard } = $props();

	const feed = $derived(board.history.feed);
</script>

<section aria-labelledby="recent">
	<div class="mb-3 flex items-baseline justify-between gap-2">
		<h2 id="recent" class="type-section">Recent</h2>
		<a href={HISTORY_PATH} class="type-meta inline-flex items-center gap-0.5 hover:text-foreground">
			Full history
			<ChevronRight class="size-4" aria-hidden="true" />
		</a>
	</div>

	{#if feed.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading recent activity">
			{#each { length: RECENT_RUNS }, i (i)}
				<Skeleton class="h-12 w-full" />
			{/each}
		</div>
	{:else if feed.status === LoadStatus.ERROR}
		<LoadError what="recent activity" detail={feed.error} onRetry={() => feed.retry()} />
	{:else if feed.empty}
		<p class="type-meta">Nothing has happened yet.</p>
	{:else}
		<ul class="divide-y rounded-xl border">
			{#each board.recent as run (run.key)}
				<RunRow
					{run}
					open={board.openRuns.has(run.key)}
					onToggle={() => board.toggleRun(run.key)}
				/>
			{/each}
		</ul>
	{/if}
</section>
