<script lang="ts">
	import type { Snippet } from 'svelte';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';

	/** One section of the right column on Activity: a heading with a link or a button to all of it. */
	let {
		title,
		count,
		more,
		href,
		onMore,
		children
	}: {
		title: string;
		count?: number;
		/** The text of the link or button. */
		more: string;
		href?: string;
		onMore?: () => void;
		children: Snippet;
	} = $props();

	const MORE_CLASS = 'type-meta -my-2 inline-flex items-center gap-0.5 py-2 hover:text-foreground';
</script>

<section aria-label={title} class="min-w-0">
	<div class="mb-3 flex items-baseline justify-between gap-2">
		<h2 class="type-section">
			{title}
			{#if count !== undefined}
				<span class="ml-1 font-normal text-muted-foreground tabular-nums">{count}</span>
			{/if}
		</h2>
		<svelte:element
			this={href ? 'a' : 'button'}
			{href}
			type={href ? undefined : 'button'}
			role={href ? 'link' : 'button'}
			class={MORE_CLASS}
			aria-label="{more}: {title}"
			onclick={onMore}
		>
			{more}
			<ChevronRight class="size-4" aria-hidden="true" />
		</svelte:element>
	</div>
	{@render children()}
</section>
