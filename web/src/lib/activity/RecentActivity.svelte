<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { titlePath } from '$lib/catalog/images';
	import { cn } from '$lib/utils';
	import { LoadStatus } from './activity-source';
	import { ActivitySheet, RECENT_ENTRIES, type ActivityBoard } from './activity-board.svelte';
	import { formatWhen, isAlert } from './format';

	let { board }: { board: ActivityBoard } = $props();

	const feed = $derived(board.history.feed);
</script>

<section aria-labelledby="recent">
	<div class="mb-3 flex items-baseline justify-between gap-2">
		<h2 id="recent" class="text-sm font-semibold">Recent</h2>
		<Button
			variant="ghost"
			size="sm"
			class="-my-1.5 text-xs text-muted-foreground"
			onclick={() => board.open(ActivitySheet.HISTORY)}
		>
			Full history
			<ChevronRight />
		</Button>
	</div>

	{#if feed.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading recent activity">
			{#each { length: RECENT_ENTRIES }, i (i)}
				<Skeleton class="h-9 w-full" />
			{/each}
		</div>
	{:else if feed.status === LoadStatus.ERROR}
		<div class="flex flex-wrap items-center gap-3 text-sm" role="alert">
			<span class="text-destructive">{feed.error}</span>
			<Button size="sm" variant="outline" onclick={() => feed.retry()}>Retry</Button>
		</div>
	{:else if feed.empty}
		<p class="text-sm text-muted-foreground">Nothing has happened yet.</p>
	{:else}
		<ol class="flex flex-col gap-3">
			{#each board.recent as entry (entry.eventId)}
				<li class="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 text-sm">
					<div class="min-w-0">
						{#if entry.titleId && entry.titleName}
							<a class="block truncate font-medium hover:underline" href={titlePath(entry.titleId)}>
								{entry.titleName}
							</a>
						{:else if entry.titleName}
							<span class="block truncate font-medium">{entry.titleName}</span>
						{/if}
						<p
							class={cn(
								'text-xs text-muted-foreground',
								isAlert(entry.severity) && 'text-destructive'
							)}
						>
							{entry.text}
						</p>
					</div>
					<time class="text-xs text-muted-foreground" datetime={entry.at}>
						{formatWhen(entry.at)}
					</time>
				</li>
			{/each}
		</ol>
	{/if}
</section>
