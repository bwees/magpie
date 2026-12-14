<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { cn } from '$lib/utils';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import ThroughputStats from './ThroughputStats.svelte';
	import type { Throughput } from './throughput.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Switch } from '$lib/components/ui/switch';
	import * as Table from '$lib/components/ui/table';
	import type { DownloadResponse } from '$lib/sdk';
	import { formatSize, formatSpeed } from '$lib/format';
	import DownloadState from './DownloadState.svelte';
	import ProgressBar from './ProgressBar.svelte';
	import type { DownloadsManager } from './downloads-manager.svelte';
	import { DownloadState as State, etaOrGoal, formatRatio, isFinished } from './downloads';

	let { manager, throughput }: { manager: DownloadsManager; throughput: Throughput } = $props();

	const SKELETON_ROWS = 3;
	const COLUMNS = [
		{ label: 'Title', width: '' },
		{ label: 'Progress', width: 'w-36' },
		{ label: 'Speed', width: 'w-24' },
		{ label: 'ETA / goal', width: 'w-28' },
		{ label: 'Size', width: 'w-20' },
		{ label: '', width: 'w-12' }
	];
</script>

{#snippet removeButton(d: DownloadResponse)}
	<Button
		size="icon-sm"
		variant="ghost"
		title="Remove"
		aria-label={`Remove ${d.releaseName}`}
		disabled={manager.removing.has(d.id)}
		onclick={() => manager.askRemove(d)}
	>
		<Trash2 />
	</Button>
{/snippet}

{#snippet heading(d: DownloadResponse)}
	<div class="flex min-w-0 items-center gap-2">
		<span class="truncate font-medium" title={d.titleName}>{d.titleName}</span>
		{#if d.state !== State.DOWNLOADING}
			<DownloadState state={d.state} />
		{/if}
	</div>
	<p class="truncate font-mono text-xs text-muted-foreground" title={d.releaseName}>
		{d.releaseName} · {d.indexer}
	</p>
{/snippet}

{#snippet goal(d: DownloadResponse)}
	{etaOrGoal(d)}
	{#if isFinished(d.state)}
		<span class="block text-xs text-muted-foreground">Ratio {formatRatio(d.ratio)}</span>
	{/if}
{/snippet}

<section aria-labelledby="downloads" class="@container">
	<h2 id="downloads" class="type-section mb-3">
		Downloads
		{#if manager.downloads.length > 0}
			<span class="ml-1 font-normal text-muted-foreground tabular-nums">
				{manager.countLabel}
			</span>
		{/if}
	</h2>

	<LoadState
		block={{
			status: manager.status,
			error: manager.error,
			empty: manager.downloads.length === 0
		}}
		what="downloads"
		empty="Nothing is downloading right now."
		onRetry={() => manager.load()}
		rows={SKELETON_ROWS}
	>
		<div class="overflow-hidden rounded-xl border bg-card">
			<ThroughputStats {throughput} />
			<div class="hidden border-t @xl:block">
				<Table.Root class="table-fixed">
					<Table.Header>
						<Table.Row>
							{#each COLUMNS as column, i (i)}
								<Table.Head class="whitespace-nowrap {column.width}">{column.label}</Table.Head>
							{/each}
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each manager.shown as d (d.id)}
							<Table.Row>
								<Table.Cell class="min-w-0">{@render heading(d)}</Table.Cell>
								<Table.Cell
									><ProgressBar
										progress={d.progress}
										label={`Download progress for ${d.titleName}`}
									/></Table.Cell
								>
								<Table.Cell class="whitespace-nowrap tabular-nums"
									>{formatSpeed(d.speedBps)}</Table.Cell
								>
								<Table.Cell class="whitespace-normal tabular-nums">{@render goal(d)}</Table.Cell>
								<Table.Cell class="whitespace-nowrap tabular-nums"
									>{formatSize(d.sizeBytes)}</Table.Cell
								>
								<Table.Cell class="text-right">{@render removeButton(d)}</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</div>

			<ul class="divide-y border-t @xl:hidden">
				{#each manager.shown as d (d.id)}
					<li class="flex flex-col gap-2 px-3 py-2.5">
						<div class="flex items-start justify-between gap-2">
							<div class="min-w-0 text-sm">{@render heading(d)}</div>
							{@render removeButton(d)}
						</div>
						<ProgressBar progress={d.progress} label={`Download progress for ${d.titleName}`} />
						<div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground tabular-nums">
							<span>{formatSpeed(d.speedBps)}</span>
							<span>{etaOrGoal(d)}</span>
							{#if isFinished(d.state)}
								<span>Ratio {formatRatio(d.ratio)}</span>
							{/if}
							<span>{formatSize(d.sizeBytes)}</span>
						</div>
					</li>
				{/each}
			</ul>
			{#if manager.folded.length > 0}
				<button
					type="button"
					class="flex w-full items-center justify-center gap-1 border-t px-3 py-2.5 text-sm text-muted-foreground transition-colors hover:bg-muted/50"
					aria-expanded={manager.showFolded}
					onclick={() => manager.toggleFolded()}
				>
					{manager.foldLabel}
					<ChevronRight
						class={cn('size-4 transition-transform', manager.showFolded && 'rotate-90')}
					/>
				</button>
			{/if}
		</div>
	</LoadState>
</section>

<ConfirmDialog
	open={manager.confirming !== undefined}
	title={`Remove the download of ${manager.confirming?.titleName ?? ''}?`}
	effect={manager.removeEffect}
	confirmLabel={manager.confirmLabel}
	destructive={manager.deleteData}
	onConfirm={() => manager.confirmRemove()}
	onCancel={() => (manager.confirming = undefined)}
>
	<p class="font-mono text-xs break-all text-muted-foreground">{manager.confirming?.releaseName}</p>
	<div class="flex items-center justify-between gap-4">
		<label for="delete-data" class="text-sm">Also delete the downloaded data</label>
		<Switch id="delete-data" bind:checked={manager.deleteData} />
	</div>
</ConfirmDialog>
