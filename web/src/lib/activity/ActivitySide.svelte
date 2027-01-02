<script lang="ts">
	import LoadError from '$lib/components/LoadError.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { STATE_LABELS, formatRatio } from '$lib/downloads/downloads';
	import { formatSize } from '$lib/format';
	import { HISTORY_PATH } from '$lib/navigation/nav';
	import { jobName, kindLabel } from '$lib/transcode/gpu-jobs';
	import { ActivitySheet, RECENT_RUNS, type ActivityBoard } from './activity-board.svelte';
	import AgentsPanel from './AgentsPanel.svelte';
	import RunRow from './RunRow.svelte';
	import SideSection from './SideSection.svelte';

	/** The right column of Activity. On a small screen it is below the work in progress. */
	let { board }: { board: ActivityBoard } = $props();

	const SHORT_ROWS = 3;
	const SHOW_ALL = 'Show all';
	const LIST = 'divide-y rounded-xl border bg-card';

	const jobs = $derived(board.jobs);
	const finished = $derived(board.downloads.finished);
	const feed = $derived(board.history.feed);
</script>

{#snippet row(name: string, detail: string)}
	<li class="px-4 py-2.5">
		<p class="type-row truncate" title={name}>{name}</p>
		<p class="type-meta truncate tabular-nums">{detail}</p>
	</li>
{/snippet}

<aside class="grid grid-cols-1 content-start gap-8 md:grid-cols-2 xl:grid-cols-1">
	{#if board.admin}
		<AgentsPanel {board} />
		{#if jobs.queuedCount + jobs.skippedCount > 0}
			<SideSection
				title="GPU queue"
				count={jobs.queuedCount}
				more={SHOW_ALL}
				onMore={() => board.open(ActivitySheet.QUEUE)}
			>
				{#if jobs.queueError}
					<LoadError
						what="the GPU queue"
						detail={jobs.queueError}
						onRetry={() => jobs.loadQueue()}
					/>
				{:else}
					<ul class={LIST}>
						{#each jobs.queuedOnPage.slice(0, SHORT_ROWS) as job (job.id)}
							{@render row(jobName(job), kindLabel(job))}
						{/each}
						{#if jobs.skippedCount > 0}
							<li class="type-meta px-4 py-2.5 tabular-nums">
								{jobs.skippedCount} skipped{#if jobs.waitingForAgent > 0}
									&nbsp;· {jobs.waitingForAgent} with no capable agent{/if}
							</li>
						{/if}
					</ul>
				{/if}
			</SideSection>
		{/if}
	{/if}
	{#if finished.length > 0}
		<SideSection
			title="Downloaded"
			count={finished.length}
			more={SHOW_ALL}
			onMore={() => board.open(ActivitySheet.DOWNLOADED)}
		>
			<ul class={LIST}>
				{#each finished.slice(0, SHORT_ROWS) as { id, titleName, state, ratio, sizeBytes } (id)}
					{@render row(
						titleName,
						`${STATE_LABELS[state] ?? state} · Ratio ${formatRatio(ratio)} · ${formatSize(sizeBytes)}`
					)}
				{/each}
			</ul>
		</SideSection>
	{/if}
	{#if board.admin}
		<SideSection title="Recent" more="History" href={HISTORY_PATH}>
			<LoadState
				block={feed}
				what="recent activity"
				empty="Nothing has happened yet."
				onRetry={() => feed.retry()}
				rows={RECENT_RUNS}
			>
				<ul class={LIST}>
					{#each board.recent as run (run.key)}
						<RunRow
							{run}
							open={board.history.isOpen(run.key)}
							onToggle={() => board.history.toggle(run.key)}
						/>
					{/each}
				</ul>
			</LoadState>
		</SideSection>
	{/if}
</aside>
