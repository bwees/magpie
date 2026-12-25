<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Popover from '$lib/components/ui/popover';

	/**
	 * The one pattern for details: a mouse hover shows them, a tap or a click shows them and keeps
	 * them open, and Escape or a click outside closes them.
	 */
	let {
		trigger,
		children,
		class: className = 'w-72',
		align = 'end',
		side = 'bottom'
	}: {
		/** Spread the props on a focusable element, such as a button. */
		trigger: Snippet<[Record<string, unknown>]>;
		children: Snippet;
		class?: string;
		align?: 'start' | 'center' | 'end';
		side?: 'top' | 'right' | 'bottom' | 'left';
	} = $props();

	const HOVER_OPEN_MS = 80;
	const HOVER_CLOSE_MS = 120;
	const SCREEN_EDGE_GAP_PX = 8;
</script>

<Popover.Root>
	<Popover.Trigger openOnHover openDelay={HOVER_OPEN_MS} closeDelay={HOVER_CLOSE_MS}>
		{#snippet child({ props })}{@render trigger(props)}{/snippet}
	</Popover.Trigger>
	<Popover.Content
		data-slot="detail-popover"
		class={className}
		{align}
		{side}
		collisionPadding={SCREEN_EDGE_GAP_PX}
		onOpenAutoFocus={(event) => event.preventDefault()}
	>
		{@render children()}
	</Popover.Content>
</Popover.Root>
