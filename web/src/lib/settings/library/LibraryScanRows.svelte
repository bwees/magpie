<script lang="ts">
	import FolderSearch from '@lucide/svelte/icons/folder-search';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { LoadStatus } from '$lib/load-status';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import type { LibraryScanManager } from './library-scan.svelte';

	let { scan, inReview }: { scan: LibraryScanManager; inReview: number } = $props();

	const counts = $derived([
		{ label: 'Found', value: scan.scan?.found ?? 0 },
		{ label: 'In the library', value: scan.scan?.linked ?? 0 },
		{ label: 'In review', value: inReview },
		{ label: 'No video', value: scan.scan?.ignored ?? 0 }
	]);
</script>

{#if scan.status === LoadStatus.LOADING}
	<Skeleton class="h-40 w-full" />
{:else if scan.status === LoadStatus.ERROR}
	<LoadError what="the library scan" detail={scan.error} onRetry={() => scan.load()} />
{:else}
	<SettingRow id="library-scan" label="Scan existing library">
		{#snippet help()}
			<span role="status">
				{#if scan.running}
					<LoaderCircle class="mr-1 inline size-4 animate-spin align-text-bottom text-primary" />
					Scanning the root folders…
				{:else if scan.scan?.finishedAt}
					Last scan <RelativeTime at={scan.scan.finishedAt} /> reported {scan.scan.reported}
					{scan.scan.reported === 1 ? 'folder' : 'folders'}.
				{:else}
					Finds folders in the root folders that Magpie doesn't know yet.
				{/if}
			</span>
		{/snippet}
		<Button
			id="library-scan"
			variant="outline"
			disabled={scan.running || scan.starting}
			onclick={() => scan.start()}
		>
			<FolderSearch />
			{scan.running ? 'Scanning…' : 'Scan library'}
		</Button>
		{#snippet below()}
			{#if scan.scan?.error}
				<p class="text-sm text-destructive" role="alert">
					The last scan stopped: {scan.scan.error}
				</p>
			{/if}
			<dl class="grid grid-cols-2 gap-2 sm:grid-cols-4" aria-label="Scanned folders">
				{#each counts as count (count.label)}
					<div class="rounded-lg border p-3">
						<dt class="text-xs text-muted-foreground">{count.label}</dt>
						<dd class="text-xl font-semibold tabular-nums">{count.value}</dd>
					</div>
				{/each}
			</dl>
		{/snippet}
	</SettingRow>
	<SettingRow
		id="rename-matched"
		label="Rename matched folders on scan"
		help="Moves matched videos and their subtitles to the naming below. Off, files stay where they are."
		inline
	>
		<Switch
			id="rename-matched"
			bind:checked={
				() => scan.scan?.renameMatched ?? false, (checked) => scan.requestRenameMatched(checked)
			}
		/>
	</SettingRow>
{/if}

<ConfirmDialog
	open={scan.confirmingRename}
	title="Move matched files on scan?"
	effect="From the next scan, Magpie moves the videos and subtitles of each matched folder to the Jellyfin naming below. Players and tools that use the old paths lose them."
	confirmLabel="Turn on moves"
	onConfirm={() => scan.confirmRename()}
	onCancel={() => scan.cancelRename()}
/>
