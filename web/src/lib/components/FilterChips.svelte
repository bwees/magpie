<script lang="ts" generics="T extends string">
	import { cn } from '$lib/utils';

	const DEFAULT_LABEL = 'Filter';

	let {
		filters,
		selected,
		labels,
		count,
		onSelect,
		label = DEFAULT_LABEL
	}: {
		filters: T[];
		selected: T;
		labels: Record<T, string>;
		/** The chip's count; undefined shows none, e.g. while its source is unknown. */
		count?: (filter: T) => number | undefined;
		onSelect: (filter: T) => void;
		/** Names the group for screen readers. */
		label?: string;
	} = $props();
</script>

<div class="-mx-4 flex gap-2 overflow-x-auto px-4 md:mx-0 md:px-0" role="group" aria-label={label}>
	{#each filters as filter (filter)}
		{@const shown = count?.(filter)}
		<button
			type="button"
			aria-pressed={selected === filter}
			class={cn(
				'shrink-0 rounded-full border px-3 py-1 text-sm whitespace-nowrap transition-colors pointer-coarse:min-h-10',
				selected === filter ? 'border-primary bg-primary text-primary-foreground' : 'hover:bg-muted'
			)}
			onclick={() => onSelect(filter)}
		>
			{labels[filter]}
			{#if shown !== undefined}
				<span class="ml-1 tabular-nums opacity-70">{shown}</span>
			{/if}
		</button>
	{/each}
</div>
