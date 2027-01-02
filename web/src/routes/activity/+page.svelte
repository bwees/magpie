<script lang="ts">
	import { onMount } from 'svelte';
	import Ban from '@lucide/svelte/icons/ban';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import * as Sheet from '$lib/components/ui/sheet';
	import { ActivityBoard, ActivitySheet, RECENT_RUNS } from '$lib/activity/activity-board.svelte';
	import InProgress from '$lib/activity/InProgress.svelte';
	import NeedsYouList from '$lib/activity/NeedsYouList.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import RunRow from '$lib/activity/RunRow.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Button } from '$lib/components/ui/button';
	import BlocklistList from '$lib/downloads/BlocklistList.svelte';
	import DownloadedList from '$lib/downloads/DownloadedList.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { getLive } from '$lib/live/live-client.svelte';
	import { AGENTS_PATH, HISTORY_PATH, NAV_ITEMS } from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import AgentsLink from '$lib/transcode/AgentsLink.svelte';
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
	const feed = board.history.feed;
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

<div class="max-w-5xl">
	<PageHeader title={NAV_ITEMS.ACTIVITY.label}>
		{#snippet actions()}
			{#if board.admin}
				<AgentsLink manager={board.agents} href={AGENTS_PATH} />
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
		<div class="flex flex-col gap-8">
			{#if board.admin}
				<NeedsYouList {inbox} />
			{/if}
			<InProgress {board} {directory} rows={board.admin ? shell.livePipeline.block.data : []} />
			{#if board.admin}
				<section aria-labelledby="recent">
					<div class="mb-3 flex items-baseline justify-between gap-2">
						<h2 id="recent" class="type-section">Recent</h2>
						<a
							href={HISTORY_PATH}
							class="type-meta inline-flex items-center gap-0.5 hover:text-foreground"
						>
							History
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
						<ul class="divide-y rounded-xl border bg-card">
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
			{/if}
		</div>
	{/if}
</div>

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
