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
		detail,
		size = StatusSize.DEFAULT,
		class: className
	}: {
		stage: StatusStage;
		/** The tooltip and screen reader text, such as "Downloading 42%". The stage name by default. */
		label?: string;
		/** More lines under the label, such as the release or the reason for a failure. */
		detail?: Snippet;
		size?: StatusSize;
		class?: string;
	} = $props();

	const style = $derived(STAGE_STYLES[stage]);
	const Icon = $derived(STAGE_ICONS[stage]);
	const text = $derived(label ?? style.label);
</script>

<DetailPopover class="w-auto max-w-72 px-3 py-2" align="center" side="top">
	{#snippet trigger(props)}
		<button
			{...props}
			type="button"
			aria-label={text}
			data-slot="status-icon"
			data-stage={stage}
			class={cn(
				'inline-flex shrink-0 items-center justify-center rounded-full outline-none focus-visible:ring-3 focus-visible:ring-ring/50',
				ICON_SIZE_CLASSES[size],
				TONE_SOFT[style.tone],
				className
			)}
		>
			<Icon class={cn(GLYPH_SIZE_CLASSES[size], style.running && 'motion-safe:animate-spin')} />
		</button>
	{/snippet}
	<p class="type-row">{text}</p>
	{#if detail}
		<div class="type-meta">{@render detail()}</div>
	{/if}
</DetailPopover>
