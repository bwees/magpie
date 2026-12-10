<script lang="ts">
	import { onMount } from 'svelte';
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import DecisionDialogs from './DecisionDialogs.svelte';
	import RequestRow from './RequestRow.svelte';
	import { EMPTY_TEXT, FILTER_LABELS, STATUS_FILTERS } from './requests';
	import type { RequestsPage } from './requests-page.svelte';

	let { page }: { page: RequestsPage } = $props();

	const SKELETON_ROWS = ['first', 'second', 'third', 'fourth'];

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
		onSelect={(filter) => page.select(filter)}
		label="Request status"
	/>

	<LoadState
		block={page}
		what="requests"
		empty={EMPTY_TEXT[page.filter]}
		onRetry={() => page.load()}
		class="flex flex-col gap-3"
	>
		{#snippet skeleton()}
			{#each SKELETON_ROWS as key (key)}
				<Skeleton class="h-20 w-full" />
			{/each}
		{/snippet}
		<ul class="divide-y overflow-hidden rounded-xl border bg-card">
			{#each page.items as request (request.id)}
				<RequestRow {request} {page} {profiles} />
			{/each}
		</ul>
	</LoadState>
</div>

<DecisionDialogs {page} />
