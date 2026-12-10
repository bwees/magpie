<script lang="ts">
	import { onMount } from 'svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import FilterChips from '$lib/components/FilterChips.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { StatusSize } from '$lib/components/status';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import * as Table from '$lib/components/ui/table';
	import { ImageWidth, sizedImage, titlePath } from '$lib/catalog/images';
	import { POSTER_GRID } from '$lib/catalog/layout';
	import LibraryControls from '$lib/catalog/LibraryControls.svelte';
	import LibraryPosterCard from '$lib/catalog/LibraryPosterCard.svelte';
	import { LibraryLayout } from '$lib/catalog/library-titles';
	import PosterGridSkeleton from '$lib/catalog/PosterGridSkeleton.svelte';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import { videoSummary } from '$lib/library/library';
	import { getLive } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { formatSize } from '$lib/format';
	import { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import { cn } from '$lib/utils';
	import {
		FILTER_LABELS,
		MOVIE_FILTERS,
		MOVIE_SORTS,
		MoviesPage,
		SORT_LABELS
	} from './movies-page.svelte';

	const page = new MoviesPage();
	const profiles = new ProfileOptions();
	const live = getLive();

	const TABLE_COLUMNS = ['', 'Title', 'Profile', 'Status', 'Video', 'Size'];
	const SKELETON_ROWS = 6;
	const NO_VALUE = '—';

	onMount(() => {
		void page.load();
		void profiles.load();
		return page.watch(live);
	});

	/** The filter's own error shows in place of its results, so the banner leaves it out. */
	const resultsFailed = $derived(page.results.status === LoadStatus.ERROR);
</script>

<div class="mb-4 flex flex-wrap items-center gap-x-3 gap-y-2">
	<h1 class="text-2xl font-semibold tracking-tight">Movies</h1>
	{#if page.titles.ready}
		<span class="type-meta tabular-nums">{page.rows.length} movies</span>
	{/if}
	<div class="ml-auto flex items-center gap-2">
		<LibraryControls
			sort={page.sort}
			sorts={MOVIE_SORTS}
			labels={SORT_LABELS}
			layout={page.layout}
			onSort={(sort) => void page.sortBy(sort)}
			onLayout={(layout) => (page.layout = layout)}
		/>
	</div>
</div>

<div class="mb-5">
	<FilterChips
		filters={MOVIE_FILTERS}
		selected={page.filter}
		labels={FILTER_LABELS}
		count={(filter) => page.count(filter)}
		onSelect={(filter) => page.select(filter)}
	/>
</div>

{#if page.titles.ready && !resultsFailed && (page.stages.error || page.files.error)}
	<div class="mb-4 flex flex-col gap-2">
		{#if page.stages.error}
			<LoadError
				what="pipeline stages"
				detail={page.stages.error}
				onRetry={() => page.stages.load()}
			/>
		{/if}
		{#if page.files.error}
			<LoadError what="files" detail={page.files.error} onRetry={() => page.files.load()} />
		{/if}
	</div>
{/if}

{#snippet grid()}
	<div class={POSTER_GRID}>
		{#each page.shown as row (row.title.id)}
			<LibraryPosterCard
				titleId={row.title.id}
				name={row.title.name}
				poster={row.title.images.poster}
				status={page.statusOf(row)}
			>
				{#snippet meta()}{row.title.year || NO_VALUE}{/snippet}
			</LibraryPosterCard>
		{/each}
	</div>
{/snippet}

{#snippet skeleton()}
	{#if page.layout === LibraryLayout.LIST}
		<div class="hidden flex-col gap-2 md:flex">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-12 w-full rounded-lg" />
			{/each}
		</div>
		<div class="md:hidden"><PosterGridSkeleton /></div>
	{:else}
		<PosterGridSkeleton />
	{/if}
{/snippet}

<LoadState
	block={page.titles}
	what="movies"
	empty="No movies yet. Search above to add one."
	onRetry={() => page.load()}
	{skeleton}
>
	<LoadState
		block={page.results}
		what={FILTER_LABELS[page.filter].toLowerCase() + ' movies'}
		empty="No movies match this filter."
		onRetry={() => page.load()}
		{skeleton}
	>
		{#if page.layout === LibraryLayout.GRID}
			{@render grid()}
		{:else}
			<div class="md:hidden">{@render grid()}</div>
			<div class="hidden overflow-hidden rounded-xl border bg-card md:block">
				<Table.Root>
					<Table.Header>
						<Table.Row>
							{#each TABLE_COLUMNS as column, i (i)}
								<Table.Head
									class={cn(i === 0 && 'w-12', i === TABLE_COLUMNS.length - 1 && 'text-right')}
								>
									{column}
								</Table.Head>
							{/each}
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each page.shown as row (row.title.id)}
							{@const file = row.files[0]}
							{@const status = page.statusOf(row)}
							<Table.Row>
								<Table.Cell>
									<PosterImage
										src={sizedImage(row.title.images.poster, ImageWidth.THUMB)}
										alt=""
										class="w-8 rounded-sm"
									/>
								</Table.Cell>
								<Table.Cell class="font-medium">
									<a href={titlePath(row.title.id)} class="hover:underline">{row.title.name}</a>
									<span class="font-normal text-muted-foreground">({row.title.year})</span>
								</Table.Cell>
								<Table.Cell>{profiles.name(row.title.profileId) ?? NO_VALUE}</Table.Cell>
								<Table.Cell>
									{#if status}
										<span class="flex items-center gap-2">
											<StatusIcon
												stage={status.stage}
												label={status.label}
												size={StatusSize.SMALL}
											/>
											<span class="truncate">{status.label}</span>
										</span>
									{:else}
										<span class="text-muted-foreground">{NO_VALUE}</span>
									{/if}
								</Table.Cell>
								<Table.Cell class="text-xs text-muted-foreground">
									{file ? videoSummary(file) : NO_VALUE}
								</Table.Cell>
								<Table.Cell class="text-right tabular-nums">
									{file ? formatSize(file.size) : NO_VALUE}
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</div>
		{/if}
	</LoadState>
</LoadState>
