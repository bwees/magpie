<script lang="ts">
	import LoadState from '$lib/components/LoadState.svelte';
	import { POSTER_GRID } from '$lib/catalog/layout';
	import LibraryPosterCard from '$lib/catalog/LibraryPosterCard.svelte';
	import PosterGridSkeleton from '$lib/catalog/PosterGridSkeleton.svelte';
	import { MediaKind } from '$lib/catalog/title-page.svelte';
	import { Route } from '$lib/navigation/nav';
	import type { RecentlyActive } from './recently-active.svelte';

	let { recent }: { recent: RecentlyActive } = $props();

	const UNKNOWN_TITLE = 'Unknown title';
	const KIND_LABELS: Record<string, string> = {
		[MediaKind.MOVIE]: 'Movie',
		[MediaKind.SERIES]: 'Series'
	};
</script>

<section aria-labelledby="recently-active">
	<div class="mb-3 flex items-baseline justify-between">
		<h2 id="recently-active" class="text-sm font-semibold">Recently active</h2>
		<a href={Route.MOVIES} class="text-xs text-muted-foreground hover:underline">View library →</a>
	</div>
	<LoadState
		block={recent.block}
		what="recent activity"
		empty="Nothing has happened in your library yet."
		onRetry={() => recent.load()}
	>
		{#snippet skeleton()}
			<PosterGridSkeleton />
		{/snippet}
		<div class={POSTER_GRID}>
			{#each recent.rows as row (row.titleId)}
				{@const title = recent.directory.get(row.titleId)}
				<LibraryPosterCard
					titleId={row.titleId}
					name={title?.name ?? UNKNOWN_TITLE}
					poster={title?.images.poster}
					status={recent.status(row)}
				>
					{#snippet meta()}
						{[title?.year || undefined, title ? KIND_LABELS[title.kind] : undefined]
							.filter(Boolean)
							.join(' · ')}
					{/snippet}
				</LibraryPosterCard>
			{/each}
		</div>
	</LoadState>
</section>
