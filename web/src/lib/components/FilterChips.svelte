<script lang="ts" generics="T extends string">
	import * as Select from '$lib/components/ui/select';
	import { cn } from '$lib/utils';

	const DEFAULT_LABEL = 'Filter';
	/** More chips than this do not fit on a phone, so a select replaces them there. */
	const MAX_PHONE_CHIPS = 3;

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

	const collapses = $derived(filters.length > MAX_PHONE_CHIPS);
</script>

{#snippet text(filter: T)}
	{@const shown = count?.(filter)}
	{labels[filter]}
	{#if shown !== undefined}
		<span class="ml-1 tabular-nums opacity-70">{shown}</span>
	{/if}
{/snippet}

{#if collapses}
	<Select.Root type="single" value={selected} onValueChange={(value) => onSelect(value as T)}>
		<Select.Trigger class="w-full md:hidden" aria-label={label}>
			<span>{@render text(selected)}</span>
		</Select.Trigger>
		<Select.Content>
			{#each filters as filter (filter)}
				<Select.Item value={filter} label={labels[filter]}>
					<span>{@render text(filter)}</span>
				</Select.Item>
			{/each}
		</Select.Content>
	</Select.Root>
{/if}
<div
	class={cn('flex flex-wrap gap-2', collapses && 'hidden md:flex')}
	role="group"
	aria-label={label}
>
	{#each filters as filter (filter)}
		<button
			type="button"
			aria-pressed={selected === filter}
			class={cn(
				'shrink-0 rounded-full border px-3 py-1 text-sm whitespace-nowrap transition-colors pointer-coarse:min-h-10',
				selected === filter ? 'border-primary bg-primary text-primary-foreground' : 'hover:bg-muted'
			)}
			onclick={() => onSelect(filter)}
		>
			{@render text(filter)}
		</button>
	{/each}
</div>
