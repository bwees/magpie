<script lang="ts">
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import IssueRow from './IssueRow.svelte';
	import IssueThreadSheet from './IssueThreadSheet.svelte';
	import RegrabWarningDialog from './RegrabWarningDialog.svelte';
	import { ISSUE_FILTERS, ISSUE_FILTER_LABELS, IssueFilter } from './issues';
	import type { IssuesTab } from './issues-tab.svelte';

	let { tab, onFilter }: { tab: IssuesTab; onFilter: () => void } = $props();

	const SKELETON_ROWS = 3;
</script>

<div class="flex flex-col gap-4">
	<FilterChips
		filters={ISSUE_FILTERS}
		selected={tab.filter}
		labels={ISSUE_FILTER_LABELS}
		count={(filter) => (filter === IssueFilter.OPEN ? tab.openCount : undefined)}
		onSelect={(filter) => {
			void tab.select(filter);
			onFilter();
		}}
		label="Issue status"
	/>

	<LoadState
		block={tab}
		what="issues"
		empty={tab.emptyText}
		onRetry={() => tab.load()}
		rows={SKELETON_ROWS}
		rowClass="h-20"
	>
		<ul class="divide-y rounded-xl border bg-card px-4">
			{#each tab.items as issue (issue.id)}
				<IssueRow {issue} {tab} />
			{/each}
		</ul>
	</LoadState>
</div>

<IssueThreadSheet {tab} />
<RegrabWarningDialog fix={tab.fix} />
