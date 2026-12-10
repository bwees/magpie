<script lang="ts">
	import { formatSize } from '$lib/format';
	import { SIZE_BINS, type ReleaseFilter } from './release-filter.svelte';

	let { filter }: { filter: ReleaseFilter } = $props();

	const EMPTY_BIN_PERCENT = 4;
	const tallest = $derived(Math.max(1, ...filter.bins));
	const rangeLabel = $derived.by(() => {
		const { minBytes, maxBytes } = filter;
		if (minBytes === undefined && maxBytes === undefined) return 'Any size';
		if (minBytes === undefined) return `Up to ${formatSize(maxBytes as number)}`;
		if (maxBytes === undefined) return `${formatSize(minBytes)} and up`;
		return `${formatSize(minBytes)} – ${formatSize(maxBytes)}`;
	});
</script>

<div>
	<div class="mb-1 flex justify-between text-xs text-muted-foreground">
		<span>File size</span><span class="tabular-nums">{rangeLabel}</span>
	</div>
	<div class="flex h-12 items-end gap-0.5" aria-hidden="true">
		{#each filter.bins as count, i (i)}
			<div
				class={[
					'flex-1 rounded-t-sm transition-colors',
					i >= filter.lowBin && i < filter.highBin ? 'bg-primary/70' : 'bg-muted'
				]}
				style:height="{count ? (count / tallest) * 100 : EMPTY_BIN_PERCENT}%"
			></div>
		{/each}
	</div>
	<div class="size-range relative h-6">
		<input
			type="range"
			min="0"
			max={SIZE_BINS}
			value={filter.lowBin}
			oninput={(e) => {
				filter.setLowBin(e.currentTarget.valueAsNumber);
				e.currentTarget.valueAsNumber = filter.lowBin;
			}}
			aria-label="Smallest file size"
		/>
		<input
			type="range"
			min="0"
			max={SIZE_BINS}
			value={filter.highBin}
			oninput={(e) => {
				filter.setHighBin(e.currentTarget.valueAsNumber);
				e.currentTarget.valueAsNumber = filter.highBin;
			}}
			aria-label="Largest file size"
		/>
	</div>
</div>

<style>
	.size-range input {
		position: absolute;
		inset: 0;
		width: 100%;
		appearance: none;
		background: transparent;
		pointer-events: none;
	}
	.size-range input::-webkit-slider-thumb {
		appearance: none;
		pointer-events: auto;
		width: 22px;
		height: 22px;
		border-radius: 9999px;
		background: var(--primary);
		border: 3px solid var(--background);
		cursor: grab;
	}
	.size-range input::-moz-range-thumb {
		pointer-events: auto;
		width: 16px;
		height: 16px;
		border-radius: 9999px;
		background: var(--primary);
		border: 3px solid var(--background);
		cursor: grab;
	}
</style>
