<script lang="ts">
	import { cn } from '$lib/utils';
	import { StatusTone, TONE_DOT } from './status';

	/** percent is 0–100; undefined shows work with no known progress. */
	let {
		percent,
		label,
		tone = StatusTone.PROCESSING,
		class: className
	}: {
		percent?: number;
		/** Names the bar for screen readers, such as "Download progress for Dune". */
		label: string;
		/** The fill colour: the status of the step that runs. */
		tone?: StatusTone;
		class?: string;
	} = $props();

	const FULL_PERCENT = 100;
	const UNKNOWN_PROGRESS = 'Progress unknown';
</script>

<div
	class={cn('h-1 overflow-hidden rounded-full bg-muted', className)}
	role="progressbar"
	aria-label={label}
	aria-valuemin={0}
	aria-valuemax={FULL_PERCENT}
	aria-valuenow={percent}
	aria-valuetext={percent === undefined ? UNKNOWN_PROGRESS : undefined}
>
	{#if percent === undefined}
		<!-- Stripes across the whole track: no edge that reads as a fraction. -->
		<div data-slot="progress-unknown" class={cn('progress-unknown h-full', TONE_DOT[tone])}></div>
	{:else}
		<div
			class={cn('h-full rounded-full transition-[width]', TONE_DOT[tone])}
			style:width="{percent}%"
		></div>
	{/if}
</div>

<style>
	.progress-unknown {
		--stripe: 0.5rem;
		opacity: 0.55;
		mask-image: repeating-linear-gradient(
			-45deg,
			black 0 var(--stripe),
			transparent var(--stripe) calc(var(--stripe) * 2)
		);
		mask-size: calc(var(--stripe) * 2 * 1.4142) 100%;
		animation: progress-unknown-move 1s linear infinite;
	}

	@keyframes progress-unknown-move {
		to {
			mask-position: calc(var(--stripe) * 2 * 1.4142) 0;
		}
	}

	@media (prefers-reduced-motion: reduce) {
		.progress-unknown {
			animation: none;
		}
	}
</style>
