<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';
	import DetailPopover from './DetailPopover.svelte';
	import {
		GLYPH_SIZE_CLASSES,
		ICON_SIZE_CLASSES,
		STAGE_STYLES,
		StatusSize,
		StatusStage,
		TONE_SOFT
	} from './status';
	import { STAGE_ICONS } from './status-icons';

	let {
		stage,
		label,
		name,
		detail,
		size = StatusSize.DEFAULT,
		tabindex,
		class: className
	}: {
		stage: StatusStage;
		/** The tooltip and screen reader text, such as "Downloading 42%". The stage name by default. */
		label?: string;
		/** What the icon is for, "S04E02". It starts the screen reader text only. */
		name?: string;
		/** Replaces the label in the popover, such as the steps of an episode. */
		detail?: Snippet;
		size?: StatusSize;
		/** -1 when a link next to the icon already names the status. */
		tabindex?: number;
		class?: string;
	} = $props();

	const style = $derived(STAGE_STYLES[stage]);
	const Icon = $derived(STAGE_ICONS[stage]);
	const text = $derived(label ?? style.label);
</script>

<DetailPopover class={detail ? 'w-80 p-4' : 'w-auto max-w-72 px-3 py-2'} align="center" side="top">
	{#snippet trigger(props)}
		<button
			{...props}
			type="button"
			{tabindex}
			aria-label={name ? `${name}: ${text}` : text}
			data-slot="status-icon"
			data-stage={stage}
			class={cn(
				'relative inline-flex shrink-0 items-center justify-center rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50 before:absolute before:-inset-1.5',
				ICON_SIZE_CLASSES[size],
				TONE_SOFT[style.tone],
				className
			)}
		>
			<Icon class={cn(GLYPH_SIZE_CLASSES[size], style.running && 'motion-safe:animate-spin')} />
		</button>
	{/snippet}
	{#if detail}
		<div class="type-meta">{@render detail()}</div>
	{:else}
		<p class="type-row">{text}</p>
	{/if}
</DetailPopover>
