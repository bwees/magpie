<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';

	/** The one 24 px page title in the content. The top bar does not repeat it. */
	let {
		title,
		meta,
		actions,
		class: className
	}: {
		title: string;
		/** Counts or a short fact after the title, such as "3 online · 1 offline". */
		meta?: string;
		actions?: Snippet;
		class?: string;
	} = $props();
</script>

<header class={cn('mb-6 flex flex-wrap items-center gap-x-3 gap-y-2', className)}>
	<h1 class="type-page-title">{title}</h1>
	{#if meta}
		<span class={cn('type-meta', actions && 'order-last w-full sm:order-none sm:w-auto')}
			>{meta}</span
		>
	{/if}
	{#if actions}
		<div class="ml-auto flex items-center gap-2">{@render actions()}</div>
	{/if}
</header>
