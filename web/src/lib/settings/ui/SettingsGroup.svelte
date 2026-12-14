<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';

	let {
		title,
		description,
		action,
		class: className,
		children
	}: {
		title: string;
		description?: string;
		action?: Snippet;
		class?: string;
		children: Snippet;
	} = $props();
</script>

<section class={cn('grid gap-3', className)}>
	<div class="flex items-end justify-between gap-4">
		<div class="grid gap-0.5">
			<h2 class="type-section">{title}</h2>
			{#if description}
				<p class="type-meta">{description}</p>
			{/if}
		</div>
		{@render action?.()}
	</div>
	<div class="divide-y overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
		{@render children()}
	</div>
</section>
