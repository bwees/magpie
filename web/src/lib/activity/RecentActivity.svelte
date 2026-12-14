<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import LoadState from '$lib/components/LoadState.svelte';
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

	<LoadState
		block={feed}
		what="recent activity"
		empty="Nothing has happened yet."
		onRetry={() => feed.retry()}
		rows={RECENT_RUNS}
	>
		<ul class="divide-y rounded-xl border">
			{#each board.recent as run (run.key)}
				<RunRow
					{run}
					open={board.history.isOpen(run.key)}
					onToggle={() => board.history.toggle(run.key)}
				/>
			{/each}
		</ul>
	</LoadState>
</section>
