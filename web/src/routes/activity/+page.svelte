<script lang="ts">
	import { onMount } from 'svelte';
	import Ban from '@lucide/svelte/icons/ban';
	import * as Sheet from '$lib/components/ui/sheet';
	import { ActivityBoard, ActivitySheet } from '$lib/activity/activity-board.svelte';
	import ActivitySide from '$lib/activity/ActivitySide.svelte';
	import InProgress from '$lib/activity/InProgress.svelte';
	import NeedsYouList from '$lib/activity/NeedsYouList.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Button } from '$lib/components/ui/button';
	import BlocklistList from '$lib/downloads/BlocklistList.svelte';
	import DownloadedList from '$lib/downloads/DownloadedList.svelte';
	import RemoveDownloadDialog from '$lib/downloads/RemoveDownloadDialog.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { getLive } from '$lib/live/live-client.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import GpuQueue from '$lib/transcode/GpuQueue.svelte';

	const SHEET_TITLES: Record<ActivitySheet, string> = {
		[ActivitySheet.BLOCKLIST]: 'Blocklist',
		[ActivitySheet.QUEUE]: 'GPU queue',
		[ActivitySheet.DOWNLOADED]: 'Downloaded'
	};

	const live = getLive();
	const shell = getShell();
	const board = new ActivityBoard(getSession().isAdmin);
	const directory = new TitleDirectory();
	const inbox = new ProblemsInbox({ list: shell.attention, directory });
	const down = $derived(
		board.down && (!board.admin || inbox.list.block.status === LoadStatus.ERROR)
	);

	function retry(): void {
		void board.load();
		void inbox.list.load();
	}

	onMount(() => board.start(live));
</script>

<svelte:head>
	<title>{NAV_ITEMS.ACTIVITY.label} · Magpie</title>
</svelte:head>

<PageHeader title={NAV_ITEMS.ACTIVITY.label}>
	{#snippet actions()}
		{#if board.admin}
			<Button variant="outline" size="sm" onclick={() => board.open(ActivitySheet.BLOCKLIST)}>
				<Ban />
				Blocklist
			</Button>
		{/if}
	{/snippet}
</PageHeader>

{#if down}
	<LoadError what="activity" detail={board.downloads.error} onRetry={retry} />
{:else}
	<div class="grid grid-cols-1 gap-8 xl:grid-cols-[minmax(0,1fr)_340px]">
		<div class="flex min-w-0 flex-col gap-8">
			{#if board.admin}
				<NeedsYouList {inbox} />
			{/if}
			<InProgress {board} {directory} rows={board.admin ? shell.livePipeline.block.data : []} />
		</div>
		<ActivitySide {board} />
	</div>
{/if}

<Sheet.Root
	open={board.sheetOpen}
	onOpenChange={(open) => {
		if (!open) board.close();
	}}
>
	<Sheet.Content class="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-lg">
		{#if board.sheet}
			<Sheet.Header class="border-b">
				<Sheet.Title>{SHEET_TITLES[board.sheet]}</Sheet.Title>
			</Sheet.Header>
			<div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
				{#if board.sheet === ActivitySheet.BLOCKLIST}
					<BlocklistList manager={board.blocklist} />
				{:else if board.sheet === ActivitySheet.QUEUE}
					<GpuQueue manager={board.jobs} />
				{:else}
					<DownloadedList manager={board.downloads} />
				{/if}
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>

<RemoveDownloadDialog manager={board.downloads} />
