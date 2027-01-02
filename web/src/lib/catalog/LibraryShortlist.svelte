<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import { Button } from '$lib/components/ui/button';

	/** A short list above the index, such as "Missing". It opens in place to show the rest. */
	let { heading, items, row }: { heading: string; items: T[]; row: Snippet<[T]> } = $props();

	const SHORT_ROWS = 5;

	let open = $state(false);
	const shown = $derived(open ? items : items.slice(0, SHORT_ROWS));
</script>

<section aria-label={heading} class="min-w-0">
	<div class="mb-1 flex h-8 items-center justify-between gap-2 px-2">
		<h2 class="type-section">
			{heading}
			<span class="ml-1 font-normal text-muted-foreground tabular-nums">{items.length}</span>
		</h2>
		{#if items.length > SHORT_ROWS}
			<Button
				variant="ghost"
				size="sm"
				class="-mr-2 text-muted-foreground"
				aria-expanded={open}
				onclick={() => (open = !open)}
			>
				{open ? 'Show less' : 'Show all'}
			</Button>
		{/if}
	</div>
	<ul>
		{#each shown as item (item)}
			{@render row(item)}
		{/each}
	</ul>
</section>
