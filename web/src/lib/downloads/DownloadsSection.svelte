<script lang="ts">
	import ArrowDownToLine from '@lucide/svelte/icons/arrow-down-to-line';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import * as AlertDialog from '$lib/components/ui/alert-dialog';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import * as Table from '$lib/components/ui/table';
	import { LoadStatus } from '$lib/load-status';
	import type { DownloadResponse } from '$lib/sdk';
	import { formatSpeed } from '$lib/format';
	import { formatSize } from '$lib/search/format';
	import DownloadState from './DownloadState.svelte';
	import ProgressBar from './ProgressBar.svelte';
	import type { DownloadsManager } from './downloads-manager.svelte';
	import { DownloadState as State, etaOrGoal, formatRatio, isFinished } from './downloads';

	let { manager }: { manager: DownloadsManager } = $props();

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
	<h2 id="downloads" class="mb-3 text-sm font-semibold">
		Downloads
		{#if manager.downloads.length > 0}
			<span class="ml-1 font-normal text-muted-foreground tabular-nums">
				{manager.downloads.length}
			</span>
		{/if}
	</h2>

	{#if manager.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading downloads">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-12 w-full rounded-lg" />
			{/each}
		</div>
	{:else if manager.status === LoadStatus.ERROR}
		<div
			class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm"
			role="alert"
		>
			<span class="text-destructive">{manager.error}</span>
			<Button variant="outline" size="sm" onclick={() => manager.load()}>Retry</Button>
		</div>
	{:else if manager.downloads.length === 0}
		<p
			class="flex items-center justify-center gap-2 rounded-xl border border-dashed p-6 text-sm text-muted-foreground"
		>
			<ArrowDownToLine class="size-4" />
			Nothing is downloading right now.
		</p>
	{:else}
		<div class="hidden rounded-xl border @xl:block">
			<Table.Root class="table-fixed">
				<Table.Header>
					<Table.Row>
						{#each COLUMNS as column, i (i)}
							<Table.Head class="whitespace-nowrap {column.width}">{column.label}</Table.Head>
						{/each}
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each manager.downloads as d (d.id)}
						<Table.Row>
							<Table.Cell class="min-w-0">{@render heading(d)}</Table.Cell>
							<Table.Cell><ProgressBar progress={d.progress} /></Table.Cell>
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

		<ul class="flex flex-col gap-3 @xl:hidden">
			{#each manager.downloads as d (d.id)}
				<li class="flex flex-col gap-2 rounded-xl border p-3">
					<div class="flex items-start justify-between gap-2">
						<div class="min-w-0 text-sm">{@render heading(d)}</div>
						{@render removeButton(d)}
					</div>
					<ProgressBar progress={d.progress} />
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
	{/if}
</section>

<AlertDialog.Root
	open={manager.confirming !== undefined}
	onOpenChange={(open) => {
		if (!open) manager.confirming = undefined;
	}}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Remove this download?</AlertDialog.Title>
			<AlertDialog.Description class="font-mono text-xs break-all">
				{manager.confirming?.releaseName}
			</AlertDialog.Description>
		</AlertDialog.Header>
		<div class="flex items-center justify-between gap-4">
			<label for="delete-data" class="text-sm">Also delete the downloaded data</label>
			<Switch id="delete-data" bind:checked={manager.deleteData} />
		</div>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class="bg-destructive text-white hover:bg-destructive/90"
				onclick={() => manager.confirmRemove()}
			>
				Remove
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
