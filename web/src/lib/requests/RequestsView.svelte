<script lang="ts">
	import { onMount } from 'svelte';
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import DecisionDialogs from './DecisionDialogs.svelte';
	import RequestRow from './RequestRow.svelte';
	import { EMPTY_TEXT, FILTER_LABELS, STATUS_FILTERS } from './requests';
	import type { RequestsPage } from './requests-page.svelte';

	let { page, onFilter }: { page: RequestsPage; onFilter: () => void } = $props();

	const SKELETON_ROWS = 4;

	const profiles = new ProfileOptions();

	onMount(() => {
		void profiles.load();
	});
</script>

<div class="flex flex-col gap-4">
	<FilterChips
		filters={STATUS_FILTERS}
		selected={page.filter}
		labels={FILTER_LABELS}
		count={(filter) => page.count(filter)}
		onSelect={(filter) => {
			void page.select(filter);
			onFilter();
		}}
		label="Request status"
	/>

	<LoadState
		block={page}
		what="requests"
		empty={EMPTY_TEXT[page.filter]}
		onRetry={() => page.load()}
		rows={SKELETON_ROWS}
		rowClass="h-20"
	>
		<ul class="divide-y overflow-hidden rounded-xl border bg-card">
			{#each page.items as request (request.id)}
				<RequestRow {request} {page} {profiles} />
			{/each}
		</ul>
	</LoadState>
</div>

<DecisionDialogs {page} />
