<script lang="ts">
	import type { Snippet } from 'svelte';

	/** One group of the Title settings: a heading on the left, its rows on the right. */
	let { heading, children }: { heading: string; children: Snippet } = $props();
</script>

<section class="grid gap-4 p-4 md:grid-cols-[9rem_1fr] md:p-5" aria-label={heading}>
	<h3 class="type-section">{heading}</h3>
	<div class="grid min-w-0 gap-5">
		{@render children()}
	</div>
</section>
