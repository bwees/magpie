<script lang="ts">
	import { onMount } from 'svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { POSTER_GRID } from '$lib/catalog/layout';
	import LibraryControls from '$lib/catalog/LibraryControls.svelte';
	import LibraryPosterCard from '$lib/catalog/LibraryPosterCard.svelte';
	import { seriesStatus } from '$lib/catalog/library-status';
	import { LibraryLayout } from '$lib/catalog/library-titles';
	import PosterGridSkeleton from '$lib/catalog/PosterGridSkeleton.svelte';
	import { formatSize } from '$lib/format';
	import { getLive } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import CoverageBar from './CoverageBar.svelte';
	import SeriesRowItem from './SeriesRowItem.svelte';
	import {
		FILTER_LABELS,
		SERIES_STATUS_LABELS,
		SORT_LABELS,
		TV_FILTERS,
		TV_SORTS,
		TvPage,
		episodeCoverage
	} from './tv-page.svelte';

	const page = new TvPage();
	const profiles = new ProfileOptions();
	const live = getLive();

	const SKELETON_ROWS = 6;

	onMount(() => {
		void page.load();
		void profiles.load();
		return page.watch(live);
	});

	const coverageLoading = $derived(page.coverage.status === LoadStatus.LOADING);
	/** The filter's own error shows in place of its results, so the banner leaves it out. */
	const resultsFailed = $derived(page.results.status === LoadStatus.ERROR);
</script>

<div class="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2">
	<h1 class="text-2xl font-semibold tracking-tight">TV</h1>
	{#if page.series.ready}
		<span class="type-meta tabular-nums">
			{page.rows.length} series{page.coverage.ready ? ` · ${formatSize(page.totalSize)}` : ''}
		</span>
	{/if}
	<div class="ml-auto flex items-center gap-2">
		<LibraryControls
			sort={page.sort}
			sorts={TV_SORTS}
			labels={SORT_LABELS}
			layout={page.layout}
			onSort={(sort) => void page.sortBy(sort)}
			onLayout={(layout) => (page.layout = layout)}
		/>
	</div>
</div>

<div class="mb-5">
	<FilterChips
		filters={TV_FILTERS}
		selected={page.filter}
		labels={FILTER_LABELS}
		count={(filter) => page.count(filter)}
		onSelect={(filter) => page.select(filter)}
	/>
</div>

{#if page.series.ready && !resultsFailed && page.coverage.error}
	<div class="mb-4">
		<LoadError
			what="episode coverage"
			detail={page.coverage.error}
			onRetry={() => page.coverage.load()}
		/>
	</div>
{/if}

{#snippet skeleton()}
	{#if page.layout === LibraryLayout.LIST}
		<div class="hidden flex-col gap-2 md:flex">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-16 w-full rounded-lg" />
			{/each}
		</div>
		<div class="md:hidden"><PosterGridSkeleton /></div>
	{:else}
		<PosterGridSkeleton />
	{/if}
{/snippet}

{#snippet grid()}
	<div class={POSTER_GRID}>
		{#each page.shown as row (row.title.id)}
			{@const counts = episodeCoverage(row)}
			<LibraryPosterCard
				titleId={row.title.id}
				name={row.title.name}
				poster={row.title.images.poster}
				status={seriesStatus(row.coverage)}
			>
				{#snippet below()}<CoverageBar {row} loading={coverageLoading} />{/snippet}
				{#snippet meta()}
					<p class="truncate">
						{[row.title.year || undefined, SERIES_STATUS_LABELS[row.title.seriesStatus]]
							.filter(Boolean)
							.join(' · ')}
					</p>
					{#if row.coverage}
						<p>{counts.have}/{counts.wanted} episodes</p>
					{/if}
				{/snippet}
			</LibraryPosterCard>
		{/each}
	</div>
{/snippet}

<LoadState
	block={page.series}
	what="series"
	empty="No series yet. Search above to add one."
	onRetry={() => page.load()}
	{skeleton}
>
	<LoadState
		block={page.results}
		what="episode coverage"
		empty="No series match this filter."
		onRetry={() => page.coverage.load()}
		{skeleton}
	>
		{#if page.layout === LibraryLayout.GRID}
			{@render grid()}
		{:else}
			<div class="md:hidden">{@render grid()}</div>
			<ul class="hidden divide-y overflow-hidden rounded-xl border bg-card md:block">
				{#each page.shown as row (row.title.id)}
					<li>
						<SeriesRowItem
							{row}
							profileName={profiles.name(row.title.profileId)}
							{coverageLoading}
						/>
					</li>
				{/each}
			</ul>
		{/if}
	</LoadState>
</LoadState>
