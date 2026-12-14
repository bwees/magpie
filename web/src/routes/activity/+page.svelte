<script lang="ts">
	import { onMount } from 'svelte';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import * as Sheet from '$lib/components/ui/sheet';
	import { ActivityBoard, ActivitySheet } from '$lib/activity/activity-board.svelte';
	import NeedsYouSection from '$lib/activity/NeedsYouSection.svelte';
	import RecentActivity from '$lib/activity/RecentActivity.svelte';
	import BlocklistList from '$lib/downloads/BlocklistList.svelte';
	import DownloadsSection from '$lib/downloads/DownloadsSection.svelte';
	import { getLive, LiveStatus } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { TONE_DOT } from '$lib/components/status';
	import { cn } from '$lib/utils';
	import AgentList from '$lib/transcode/AgentList.svelte';
	import GpuQueue from '$lib/transcode/GpuQueue.svelte';
	import GpuWorkSection from '$lib/transcode/GpuWorkSection.svelte';

	const SHEET_TITLES: Record<ActivitySheet, string> = {
		[ActivitySheet.BLOCKLIST]: 'Blocklist',
		[ActivitySheet.QUEUE]: 'GPU queue'
	};

	const session = getSession();
	const live = getLive();
	const shell = getShell();
	const board = new ActivityBoard(session.isAdmin);
	const inbox = new ProblemsInbox({
		list: shell.attention,
		directory: new TitleDirectory(),
		imports: board.importActions
	});

	onMount(() => {
		const stops = [board.start(live, () => live.status === LiveStatus.OPEN)];
		if (board.admin) stops.push(inbox.watch(live));
		return () => stops.forEach((stop) => stop());
	});
</script>

<svelte:head>
	<title>{NAV_ITEMS.ACTIVITY.label} · Magpie</title>
</svelte:head>

<PageHeader title={NAV_ITEMS.ACTIVITY.label} />

{#if board.admin}
	<div class="grid grid-cols-1 gap-8 xl:grid-cols-[minmax(0,1fr)_340px]">
		<div class="flex min-w-0 flex-col gap-8">
			{#if board.liveNow}
				<section aria-labelledby="live-now">
					<h2 id="live-now" class="type-section mb-3">Live now</h2>
					{#if board.liveNow.length === 0}
						<EmptyState>Nothing is downloading or running on a GPU.</EmptyState>
					{:else}
						<ul class="grid grid-cols-1 gap-2 sm:grid-cols-3">
							{#each board.liveNow as count (count.label)}
								<li
									class="flex items-center gap-2 rounded-xl border bg-card px-3 py-2.5 text-sm tabular-nums"
								>
									<span class={cn('size-2 shrink-0 rounded-full', TONE_DOT[count.tone])}></span>
									{count.label}
								</li>
							{/each}
						</ul>
					{/if}
				</section>
			{/if}
			<NeedsYouSection {board} {inbox} />
			<DownloadsSection manager={board.downloads} throughput={board.throughput} />
			<GpuWorkSection manager={board.jobs} onShowQueue={() => board.open(ActivitySheet.QUEUE)} />
		</div>
		<aside class="flex min-w-0 flex-col gap-8">
			<AgentList {board} />
			<RecentActivity {board} />
			<button
				type="button"
				class="flex items-center justify-between gap-2 rounded-xl border px-3 py-2.5 text-left text-sm transition-colors hover:bg-muted/50"
				onclick={() => board.open(ActivitySheet.BLOCKLIST)}
			>
				<span>
					Blocklist
					{#if board.blocklist.status === LoadStatus.READY}
						<span class="ml-1 text-muted-foreground tabular-nums">
							{board.blocklist.entries.length}
							{board.blocklist.entries.length === 1 ? 'release' : 'releases'}
						</span>
					{/if}
				</span>
				<ChevronRight class="size-4 text-muted-foreground" />
			</button>
		</aside>
	</div>
{:else}
	<div class="flex flex-col gap-8">
		<DownloadsSection manager={board.downloads} throughput={board.throughput} />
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
				{:else}
					<GpuQueue manager={board.jobs} />
				{/if}
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>
