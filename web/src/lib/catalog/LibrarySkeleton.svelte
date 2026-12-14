<script lang="ts">
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { cn } from '$lib/utils';
	import { LibraryLayout } from './library-titles';
	import PosterGridSkeleton from './PosterGridSkeleton.svelte';

	/** The Movies and TV skeleton: list rows on wide screens in the list layout, posters otherwise. */
	let { layout, rowClass }: { layout: LibraryLayout; rowClass: string } = $props();

	const SKELETON_ROWS = 6;
</script>

{#if layout === LibraryLayout.LIST}
	<div class="hidden flex-col gap-2 md:flex">
		{#each { length: SKELETON_ROWS }, i (i)}
			<Skeleton class={cn('w-full rounded-lg', rowClass)} />
		{/each}
	</div>
	<div class="md:hidden"><PosterGridSkeleton /></div>
{:else}
	<PosterGridSkeleton />
{/if}
