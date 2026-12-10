<script lang="ts">
	import { onMount } from 'svelte';
	import { replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import Search from '@lucide/svelte/icons/search';
	import { HISTORY_CATEGORIES, HISTORY_CATEGORY_LABELS } from '$lib/activity/event-kinds';
	import { HistoryPage, SDK_HISTORY } from '$lib/activity/history-page.svelte';
	import { historyQueryFrom, historySearch } from '$lib/activity/history-query';
	import RunRow from '$lib/activity/RunRow.svelte';
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { getLive } from '$lib/live/live-client.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';

	const HISTORY_TITLE = 'History';
	const SKELETON_ROWS = 6;

	const live = getLive();
	const history = new HistoryPage(SDK_HISTORY, historyQueryFrom(page.url.searchParams));
	const feed = $derived(history.feed);
	const days = $derived(history.days());

	onMount(() => {
		void history.load();
		return history.connect(live);
	});

	/** Keeps the filter in the link, so a filtered view can be shared. */
	function syncUrl(): void {
		const query = historySearch(history.query);
		replaceState(query ? `?${query}` : page.url.pathname, {});
	}
</script>

<svelte:head>
	<title>{HISTORY_TITLE} · {NAV_ITEMS.ACTIVITY.label} · Magpie</title>
</svelte:head>

<a
	href={NAV_ITEMS.ACTIVITY.route}
	class="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
>
	<ChevronLeft class="size-4" aria-hidden="true" />
	Back to {NAV_ITEMS.ACTIVITY.label}
</a>

<PageHeader title={HISTORY_TITLE} meta="The last 90 days" />

<div class="flex flex-col gap-4">
	<div class="relative max-w-sm">
		<Search
			class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
			aria-hidden="true"
		/>
		<Input
			type="search"
			class="pl-8"
			placeholder="Search by title, agent or service"
			aria-label="Search the history"
			value={history.searchText}
			onchange={(event) => {
				void history.search(event.currentTarget.value);
				syncUrl();
			}}
		/>
	</div>
	<FilterChips
		filters={HISTORY_CATEGORIES}
		selected={history.category}
		labels={HISTORY_CATEGORY_LABELS}
		label="Event type"
		onSelect={(category) => {
			void history.setCategory(category);
			syncUrl();
		}}
	/>

	{#if feed.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading the history">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-14 w-full rounded-lg" />
			{/each}
		</div>
	{:else if feed.status === LoadStatus.ERROR}
		<LoadError what="the history" detail={feed.error} onRetry={() => feed.retry()} />
	{:else if feed.empty}
		<p class="type-meta">Nothing matches. Magpie keeps 90 days of history.</p>
	{:else}
		{#each days as day (day.key)}
			<section aria-label={day.label} class="flex flex-col gap-2">
				<h2 class="type-meta font-medium">{day.label}</h2>
				<ul class="divide-y rounded-xl border">
					{#each day.runs as run (run.key)}
						<RunRow
							{run}
							open={history.isOpen(run.key)}
							onToggle={() => history.toggle(run.key)}
							clock={!day.today}
						/>
					{/each}
				</ul>
			</section>
		{/each}
		{#if feed.moreError}
			<p class="text-sm text-destructive" role="alert">{feed.moreError}</p>
		{/if}
		{#if feed.hasMore}
			<Button variant="ghost" size="sm" disabled={feed.loadingMore} onclick={() => feed.loadMore()}>
				{feed.loadingMore ? 'Loading…' : 'Show older'}
			</Button>
		{/if}
	{/if}
</div>
