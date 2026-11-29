<script lang="ts">
	import { onMount } from 'svelte';
	import HardDrive from '@lucide/svelte/icons/hard-drive';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { getLive } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { formatSince } from '$lib/settings/indexers/indexer-settings';
	import { cn } from '$lib/utils';
	import DeleteStorageDialog from './DeleteStorageDialog.svelte';
	import DiskUsageCards from './DiskUsageCards.svelte';
	import StorageTable from './StorageTable.svelte';
	import { StorageManager } from './storage-manager.svelte';
	import { formatStorageSize } from './storage';

	const SKELETON_ROWS = 4;

	const manager = new StorageManager();
	const live = getLive();

	onMount(() => {
		void manager.load();
		return manager.watch(live);
	});

	const sync = $derived(manager.overview?.sync);
	const syncLabel = $derived.by(() => {
		if (sync?.running) return 'Syncing watch history…';
		if (!sync?.syncedAt) return 'Watch history not synced yet';
		return `Watch history synced ${formatSince(sync.syncedAt, new Date(manager.loadedAt))}`;
	});
</script>

<div class="mb-5 flex flex-wrap items-center gap-3">
	<h1 class="text-2xl font-semibold tracking-tight">Storage</h1>
	{#if manager.overview}
		<div class="ml-auto flex items-center gap-3 text-xs text-muted-foreground">
			<span>{syncLabel}</span>
			<Button size="sm" variant="outline" disabled={manager.syncing} onclick={() => manager.sync()}>
				<RefreshCw class={cn(manager.syncing && 'animate-spin')} />Sync now
			</Button>
		</div>
	{/if}
</div>

{#if manager.status === LoadStatus.LOADING}
	<div class="flex flex-col gap-3" aria-busy="true" aria-label="Loading storage">
		<Skeleton class="h-24 w-full rounded-xl" />
		{#each { length: SKELETON_ROWS }, i (i)}
			<Skeleton class="h-12 w-full rounded-lg" />
		{/each}
	</div>
{:else if manager.status === LoadStatus.ERROR || !manager.overview}
	<section
		class="flex flex-col items-center gap-3 rounded-xl border border-dashed p-8 text-center"
		role="alert"
	>
		<p class="text-sm text-muted-foreground">{manager.error}</p>
		<Button variant="outline" size="sm" onclick={() => manager.load()}>Retry</Button>
	</section>
{:else}
	{@const overview = manager.overview}
	<div class="flex flex-col gap-5 pb-20">
		{#if manager.syncError || overview.sync.error}
			<p
				class="rounded-lg border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive"
			>
				Last sync failed: {manager.syncError || overview.sync.error}
			</p>
		{/if}
		{#if overview.sync.syncedAt && !overview.sync.trusted}
			<p
				class="flex gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 text-sm text-amber-200"
			>
				<TriangleAlert class="mt-0.5 size-4 shrink-0" />
				None of the {overview.sync.playedPaths} videos Jellyfin has played are Magpie files. Jellyfin
				must see the library at the same paths as Magpie. Suggestions based on plays are off until it
				does.
			</p>
		{/if}

		<DiskUsageCards disks={overview.disks} />

		<div class="flex flex-wrap items-center gap-3">
			<p class="text-sm text-muted-foreground">
				{#if manager.suggestedBytes > 0}
					<span class="font-medium text-primary tabular-nums"
						>{formatStorageSize(manager.suggestedBytes)}</span
					> could be freed
				{:else}
					Nothing to suggest right now
				{/if}
			</p>
			<Input
				class="ml-auto h-8 w-full sm:w-56"
				placeholder="Filter titles…"
				aria-label="Filter titles"
				bind:value={manager.query}
			/>
		</div>

		{#if manager.sections.length === 0}
			<section
				class="flex flex-col items-center gap-3 rounded-xl border border-dashed p-8 text-center"
			>
				<HardDrive class="size-8 text-muted-foreground" />
				<p class="text-sm text-muted-foreground">
					{manager.query ? 'No titles match.' : 'No media files in the library yet.'}
				</p>
			</section>
		{:else}
			<StorageTable {manager} thresholds={overview.thresholds} now={manager.loadedAt} />
		{/if}
	</div>

	{#if manager.selectedUnits.length > 0}
		<div
			class="fixed inset-x-4 bottom-20 z-20 mx-auto flex max-w-3xl items-center justify-between gap-3 rounded-xl border bg-card px-4 py-3 text-sm shadow-lg md:bottom-6"
		>
			<span>
				{manager.selectedUnits.length} selected ·
				<span class="font-medium tabular-nums">{formatStorageSize(manager.selectedBytes)}</span>
			</span>
			<div class="flex items-center gap-2">
				<Button size="sm" variant="ghost" onclick={() => manager.clearSelection()}>Clear</Button>
				<Button
					size="sm"
					class="bg-destructive text-white hover:bg-destructive/90"
					disabled={manager.deleting}
					onclick={() => manager.askDelete()}
				>
					<Trash2 />Delete selected…
				</Button>
			</div>
		</div>
	{/if}

	<DeleteStorageDialog {manager} />
{/if}
