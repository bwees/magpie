<script lang="ts">
	import Target from '@lucide/svelte/icons/target';
	import type { ReleaseFilter } from './release-filter.svelte';
	import { segmentClass } from './segment-colors';

	let { filter }: { filter: ReleaseFilter } = $props();
</script>

{#if filter.segments.length > 0}
	<div
		class="flex h-9 gap-px overflow-x-auto rounded-lg text-xs font-medium text-white"
		role="group"
		aria-label="Filter by resolution"
	>
		{#each filter.segments as segment (segment.key)}
			<button
				type="button"
				class={[
					'flex min-w-14 items-center justify-center gap-1 px-2 transition-opacity',
					segmentClass(segment.key),
					filter.segment !== undefined && filter.segment !== segment.key && 'opacity-30'
				]}
				style:flex-grow={segment.count}
				aria-pressed={filter.segment === segment.key}
				title={segment.meetsCutoff ? 'Meets your cutoff' : undefined}
				onclick={() => filter.toggleSegment(segment.key)}
			>
				{#if segment.meetsCutoff}<Target class="size-3.5" aria-label="Meets your cutoff" />{/if}
				{segment.key}<span class="tabular-nums opacity-80">{segment.count}</span>
			</button>
		{/each}
	</div>
{/if}
