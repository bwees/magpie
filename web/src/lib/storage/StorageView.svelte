<script lang="ts">
	import { onMount } from 'svelte';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import Settings from '@lucide/svelte/icons/settings';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { getLive } from '$lib/live/live-client.svelte';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import { cn } from '$lib/utils';
	import DeleteStorageDialog from './DeleteStorageDialog.svelte';
	import StorageSummary from './StorageSummary.svelte';
	import StorageTable from './StorageTable.svelte';
	import { StorageManager } from './storage-manager.svelte';
	import { formatRelative, formatSize } from '$lib/format';
	import { NAV_ITEMS } from '$lib/navigation/nav';

	const SKELETON_ROWS = 4;
	const SUGGESTIONS_PATH = `${settingsPath(SettingsSection.LIBRARY)}#storage-suggestions`;

	const manager = new StorageManager();
	const live = getLive();

	onMount(() => {
		void manager.load();
		return manager.watch(live);
	});

	const syncText = $derived.by(() => {
		const sync = manager.overview?.sync;
		if (sync?.running) return 'Syncing watch history…';
		return sync?.syncedAt
			? `Watch history synced ${formatRelative(sync.syncedAt, manager.loadedAt)}`
			: 'Watch history not synced yet';
	});
</script>

<PageHeader title={NAV_ITEMS.STORAGE.label} meta={manager.overview && syncText}>
	{#snippet actions()}
		{#if manager.overview}
			<Button size="sm" variant="outline" disabled={manager.syncing} onclick={() => manager.sync()}>
				<RefreshCw class={cn(manager.syncing && 'animate-spin')} />Sync now
			</Button>
		{/if}
	{/snippet}
</PageHeader>

<LoadState
	block={{ status: manager.status, error: manager.error, empty: false }}
	what="storage"
	empty=""
	onRetry={() => manager.load()}
	rows={SKELETON_ROWS}
>
	{@const overview = manager.overview!}
	<div class="flex flex-col gap-5">
		{#if manager.syncError || overview.sync.error}
			<p
				class="rounded-lg border border-status-action/40 bg-status-action/5 p-3 text-sm text-status-action"
			>
				Last sync failed: {manager.syncError || overview.sync.error}
			</p>
		{/if}
		{#if overview.sync.syncedAt && !overview.sync.trusted}
			<p
				class="flex gap-2 rounded-lg border border-status-waiting/40 bg-status-waiting/10 p-3 text-sm text-status-waiting"
			>
				<TriangleAlert class="mt-0.5 size-4 shrink-0" />
				None of the {overview.sync.playedPaths} videos Jellyfin has played are Magpie files. Jellyfin
				must see the library at the same paths as Magpie. Suggestions based on plays are off until it
				does.
			</p>
		{/if}

		<StorageSummary summary={manager.summary} disks={overview.disks} />

		<div class="flex flex-wrap items-center gap-3">
			<div class="flex items-center gap-1">
				<h2 class="type-section">Suggestions</h2>
				<Button
					size="icon-sm"
					variant="ghost"
					href={SUGGESTIONS_PATH}
					class="text-muted-foreground"
					aria-label="Suggestion settings"
					title="Suggestion settings"
				>
					<Settings />
				</Button>
			</div>
			<Input
				class="ml-auto h-8 w-full sm:w-56"
				placeholder="Filter titles…"
				aria-label="Filter titles"
				bind:value={manager.query}
			/>
		</div>

		{#if manager.sections.length === 0}
			<EmptyState>
				{manager.query ? 'No titles match.' : 'No media files in the library yet.'}
			</EmptyState>
		{:else}
			<StorageTable {manager} thresholds={overview.thresholds} now={manager.loadedAt} />
		{/if}
	</div>

	{#if manager.selectedUnits.length > 0}
		<div
			class="sticky bottom-[calc(--spacing(20)+env(safe-area-inset-bottom))] z-20 mx-auto mt-5 flex max-w-3xl flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-xl border bg-card px-4 py-3 text-sm shadow-lg md:bottom-6"
		>
			<span>
				{manager.selectedUnits.length} selected ·
				<span class="font-medium tabular-nums">{formatSize(manager.selectedBytes)}</span>
			</span>
			<div class="flex items-center gap-2">
				{#if manager.hiddenUnits.length > 0}
					<Button
						size="sm"
						variant="ghost"
						onclick={() => manager.toggleSelection(manager.hiddenUnits)}
					>
						Clear {manager.hiddenUnits.length} hidden
					</Button>
				{/if}
				<Button size="sm" variant="ghost" onclick={() => manager.clearSelection()}>Clear</Button>
				<Button
					size="sm"
					class="bg-destructive text-white hover:bg-destructive/90"
					disabled={manager.deleting}
					onclick={() => manager.askDelete()}
				>
					<Trash2 />Delete…
				</Button>
			</div>
		</div>
	{/if}

	<DeleteStorageDialog {manager} />
</LoadState>
