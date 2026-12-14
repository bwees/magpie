<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';

	/** One muted sentence that says what will show here. */
	let { children, class: className }: { children: Snippet; class?: string } = $props();
</script>

<p data-slot="empty-state" class={cn('type-meta', className)}>
	{@render children()}
</p>
