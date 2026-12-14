<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus, type BlockView } from '$lib/load-status';
	import { cn } from '$lib/utils';
	import EmptyState from './EmptyState.svelte';
	import LoadError from './LoadError.svelte';

	/** The one loading, error and empty state for a block of data. */
	let {
		block,
		what,
		empty,
		onRetry,
		skeleton,
		rows,
		rowClass,
		children,
		class: className
	}: {
		block: BlockView;
		/** Names the data, such as "downloads", for "Could not load downloads." and screen readers. */
		what: string;
		/** The one-sentence empty state. */
		empty: string;
		onRetry: () => void;
		/** Rows with the shape of the content. One muted line when there is none. */
		skeleton?: Snippet;
		/** The number of plain skeleton rows, for a list of rows that look alike. */
		rows?: number;
		/** The height of one skeleton row, such as "h-14". */
		rowClass?: string;
		children: Snippet;
		class?: string;
	} = $props();
</script>

{#if block.status === LoadStatus.LOADING}
	<div
		class={cn(rows && 'flex flex-col gap-2', className)}
		aria-busy="true"
		aria-label="Loading {what}"
	>
		{#if skeleton}
			{@render skeleton()}
		{:else if rows}
			{#each { length: rows }, i (i)}
				<Skeleton class={cn('h-12 w-full rounded-lg', rowClass)} />
			{/each}
		{:else}
			<p class="type-meta">Loading {what}…</p>
		{/if}
	</div>
{:else if block.status === LoadStatus.ERROR}
	<LoadError {what} detail={block.error} {onRetry} class={className} />
{:else if block.empty}
	<EmptyState class={className}>{empty}</EmptyState>
{:else}
	{@render children()}
{/if}
