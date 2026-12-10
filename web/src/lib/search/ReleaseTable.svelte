<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import ReleaseRow from './ReleaseRow.svelte';
	import type { InteractiveSearch } from './interactive-search.svelte';
	import { FEATURE_COLUMNS } from './release-facts';
	import type { ReleaseFilter } from './release-filter.svelte';

	let { search, filter }: { search: InteractiveSearch; filter: ReleaseFilter } = $props();
</script>

<div
	class="sticky top-0 z-10 flex items-center gap-3 border-b bg-background px-4 py-2 text-[11px] text-muted-foreground md:px-6"
>
	<span class="flex-1 tabular-nums"
		>{filter.shown.length}
		{filter.shown.length === 1 ? 'release' : 'releases'}</span
	>
	{#each FEATURE_COLUMNS as feature (feature.column)}
		<span class="hidden w-14 text-center md:inline" title={feature.title}>{feature.label}</span>
	{/each}
	<span class="w-16 text-right">Size</span>
	<span class="hidden w-9 md:inline"></span>
</div>
<ul>
	{#each filter.shown as release (release.release)}
		<ReleaseRow {search} {filter} {release} />
	{:else}
		<li class="flex flex-col items-center gap-2 py-10 text-sm text-muted-foreground">
			{#if filter.filtered && search.releases.length > 0}
				Nothing matches these filters.
				<Button size="sm" variant="outline" onclick={() => filter.reset()}>Clear filters</Button>
			{:else}
				{search.completed ? 'None found' : 'Nothing yet…'}
			{/if}
		</li>
	{/each}
</ul>
