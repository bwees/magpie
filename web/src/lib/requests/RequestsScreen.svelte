<script lang="ts">
	import { page as route } from '$app/state';
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { cn } from '$lib/utils';
	import * as Tabs from '$lib/components/ui/tabs';
	import { getLive } from '$lib/live/live-client.svelte';
	import IssuesView from './IssuesView.svelte';
	import RequestsView from './RequestsView.svelte';
	import { ISSUE_FILTERS, ISSUE_QUERY } from './issues';
	import { IssuesTab } from './issues-tab.svelte';
	import {
		FilterParam,
		REQUESTS_TAB_QUERY,
		RequestsTab,
		STATUS_FILTERS,
		StatusFilter
	} from './requests';
	import { RequestsPage, type Viewer } from './requests-page.svelte';

	let { viewer }: { viewer: Viewer } = $props();

	// svelte-ignore state_referenced_locally
	const requests = new RequestsPage(viewer);
	// svelte-ignore state_referenced_locally
	const issues = new IssuesTab(viewer);
	const live = getLive();

	const linkedIssue = $derived(route.url.searchParams.get(ISSUE_QUERY));
	const linkedTab = $derived(
		linkedIssue
			? RequestsTab.ISSUES
			: (route.url.searchParams.get(REQUESTS_TAB_QUERY) as RequestsTab)
	);
	const tab = $derived(linkedTab ?? RequestsTab.REQUESTS);
	const pending = $derived(requests.count(StatusFilter.PENDING));

	/** The tab and the filters live in the link, so Back returns to them. */
	function show(next: RequestsTab): void {
		const query = new URLSearchParams({
			[REQUESTS_TAB_QUERY]: next,
			[FilterParam.REQUESTS]: requests.filter,
			[FilterParam.ISSUES]: issues.filter
		});
		void goto(`?${query}`, { replaceState: true, keepFocus: true, noScroll: true });
	}

	function restoreFilters(): void {
		const saved = (param: FilterParam) => route.url.searchParams.get(param);
		requests.filter =
			STATUS_FILTERS.find((filter) => filter === saved(FilterParam.REQUESTS)) ?? requests.filter;
		issues.filter =
			ISSUE_FILTERS.find((filter) => filter === saved(FilterParam.ISSUES)) ?? issues.filter;
	}

	onMount(() => {
		restoreFilters();
		void requests.load();
		void issues.load();
		const stopRequests = requests.watch(live);
		const stopIssues = issues.watch(live);
		return () => {
			stopRequests();
			stopIssues();
		};
	});

	$effect(() => {
		const id = linkedIssue;
		if (!id) return;
		untrack(() => void issues.open(id));
	});
</script>

<svelte:window onpagehide={() => requests.sendWaiting()} />

<PageHeader title={NAV_ITEMS.REQUESTS.label} class="mb-3" />

{#snippet countBadge(count: number, tone: StatusTone, label: string)}
	<span
		class={cn('ml-1 rounded-md px-1.5 text-xs font-medium tabular-nums', TONE_SOFT[tone])}
		aria-label={label}
	>
		{count}
	</span>
{/snippet}

<Tabs.Root value={tab} onValueChange={(value) => show(value as RequestsTab)} class="gap-4">
	<Tabs.List variant="line" class="w-full justify-start gap-5 rounded-none border-b">
		<Tabs.Trigger value={RequestsTab.REQUESTS} class="flex-none px-0.5">
			Requests
			{#if viewer.admin && pending}
				{@render countBadge(pending, StatusTone.WAITING, `${pending} pending`)}
			{/if}
		</Tabs.Trigger>
		<Tabs.Trigger value={RequestsTab.ISSUES} class="flex-none px-0.5">
			Issues
			{#if issues.openCount > 0}
				{@render countBadge(issues.openCount, StatusTone.INFO, `${issues.openCount} open`)}
			{/if}
		</Tabs.Trigger>
	</Tabs.List>
	<Tabs.Content value={RequestsTab.REQUESTS}>
		<RequestsView page={requests} onFilter={() => show(RequestsTab.REQUESTS)} />
	</Tabs.Content>
	<Tabs.Content value={RequestsTab.ISSUES}>
		<IssuesView tab={issues} onFilter={() => show(RequestsTab.ISSUES)} />
	</Tabs.Content>
</Tabs.Root>
