<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import type { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Switch } from '$lib/components/ui/switch';
	import { formatSpeed } from '$lib/format';
	import { LoadStatus } from '$lib/load-status';
	import type { PipelineRowResponse } from '$lib/sdk';
	import { ActivitySheet, type ActivityBoard } from './activity-board.svelte';
	import WorkList from './WorkList.svelte';

	let {
		board,
		rows,
		directory
	}: {
		board: ActivityBoard;
		/** The pipeline rows on the move. Empty for a file manager, who sees only downloads. */
		rows: PipelineRowResponse[];
		directory: TitleDirectory;
	} = $props();

	const SKELETON_ROWS = 3;

	const downloads = $derived(board.downloads);
	const work = $derived(board.work(rows));
	const status = $derived(
		board.workLoading && work.length === 0 ? LoadStatus.LOADING : LoadStatus.READY
	);
	const queue = $derived(board.jobs.queuedCount + board.jobs.skippedCount > 0);
	const moving = $derived(downloads.totalSpeed + downloads.totalUpload > 0);
</script>

<section aria-labelledby="in-progress">
	<div class="mb-3 flex items-baseline justify-between gap-2">
		<h2 id="in-progress" class="type-section">In progress</h2>
		{#if moving}
			<p class="type-meta flex gap-3 tabular-nums">
				<span class="inline-flex items-center gap-1">
					<ArrowDown class="size-3.5" aria-label="Download speed" />
					{formatSpeed(downloads.totalSpeed)}
				</span>
				<span class="inline-flex items-center gap-1">
					<ArrowUp class="size-3.5" aria-label="Upload speed" />
					{formatSpeed(downloads.totalUpload)}
				</span>
			</p>
		{/if}
	</div>

	{#each board.failedWork as failed (failed.what)}
		<LoadError what={failed.what} detail={failed.error} onRetry={failed.retry} class="mb-3" />
	{/each}
	{#if board.failedWork.length === 0 || work.length > 0}
		<LoadState
			block={{ status, error: '', empty: work.length === 0 }}
			what="what is in progress"
			empty="Nothing is running."
			onRetry={() => board.load()}
			rows={SKELETON_ROWS}
			rowClass="h-16"
		>
			<WorkList {work} {board} {directory} />
		</LoadState>
	{/if}

	{#if queue || downloads.finished.length > 0}
		<div class="-ml-2 mt-2 flex flex-wrap gap-1">
			{#if queue}
				<Button
					variant="ghost"
					size="sm"
					class="text-muted-foreground tabular-nums"
					onclick={() => board.open(ActivitySheet.QUEUE)}
				>
					GPU queue · {board.jobs.queuedCount}
					<ChevronRight />
				</Button>
			{/if}
			{#if downloads.finished.length > 0}
				<Button
					variant="ghost"
					size="sm"
					class="text-muted-foreground tabular-nums"
					onclick={() => board.open(ActivitySheet.DOWNLOADED)}
				>
					Downloaded · {downloads.finished.length}
					<ChevronRight />
				</Button>
			{/if}
		</div>
	{/if}
</section>

<ConfirmDialog
	open={downloads.confirming !== undefined}
	title={`Remove the download of ${downloads.confirming?.titleName ?? ''}?`}
	effect={downloads.removeEffect}
	confirmLabel={downloads.confirmLabel}
	destructive={downloads.deleteData}
	onConfirm={() => downloads.confirmRemove()}
	onCancel={() => (downloads.confirming = undefined)}
>
	<p class="font-mono text-xs break-all text-muted-foreground">
		{downloads.confirming?.releaseName}
	</p>
	<div class="flex items-center justify-between gap-4">
		<label for="delete-data" class="text-sm">Also delete the downloaded data</label>
		<Switch id="delete-data" bind:checked={downloads.deleteData} />
	</div>
</ConfirmDialog>
