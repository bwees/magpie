<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';

	let {
		id,
		title,
		description,
		action,
		class: className,
		children
	}: {
		id?: string;
		/** Leave it out when the page title says the same. */
		title?: string;
		description?: string;
		action?: Snippet;
		class?: string;
		children: Snippet;
	} = $props();
</script>

<section {id} class={cn('grid scroll-mt-20 gap-3', className)}>
	{#if title || action}
		<div class="flex items-end justify-between gap-4">
			<div class="grid gap-0.5">
				{#if title}<h2 class="type-section">{title}</h2>{/if}
				{#if description}<p class="type-meta">{description}</p>{/if}
			</div>
			{@render action?.()}
		</div>
	{/if}
	<div class="divide-y overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
		{@render children()}
	</div>
</section>
