<script lang="ts">
	import type { Snippet } from 'svelte';
	import { LoadStatus } from '$lib/load-status';
	import EmptyState from './EmptyState.svelte';
	import LoadError from './LoadError.svelte';

	interface BlockLike {
		status: LoadStatus;
		error: string;
		empty: boolean;
	}

	/** The one loading, error and empty state for a block of data. */
	let {
		block,
		what,
		empty,
		onRetry,
		skeleton,
		children,
		class: className
	}: {
		block: BlockLike;
		/** Names the data, such as "downloads", for "Could not load downloads." and screen readers. */
		what: string;
		/** The one-sentence empty state. */
		empty: string;
		onRetry: () => void;
		/** Rows with the shape of the content. One muted line when there is none. */
		skeleton?: Snippet;
		children: Snippet;
		class?: string;
	} = $props();
</script>

{#if block.status === LoadStatus.LOADING}
	<div class={className} aria-busy="true" aria-label="Loading {what}">
		{#if skeleton}
			{@render skeleton()}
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
