<script lang="ts" generics="S extends string">
	import LayoutGrid from '@lucide/svelte/icons/layout-grid';
	import List from '@lucide/svelte/icons/list';
	import * as Select from '$lib/components/ui/select';
	import * as Tooltip from '$lib/components/ui/tooltip';
	import { cn } from '$lib/utils';
	import { LibraryLayout } from './library-titles';

	/** The sort menu and the grid or list toggle of the Movies and TV pages. */
	let {
		sort,
		sorts,
		labels,
		layout,
		onSort,
		onLayout
	}: {
		sort: S;
		sorts: S[];
		labels: Record<S, string>;
		layout: LibraryLayout;
		onSort: (sort: S) => void;
		onLayout: (layout: LibraryLayout) => void;
	} = $props();

	const LAYOUTS = [
		{ value: LibraryLayout.GRID, label: 'Grid', icon: LayoutGrid },
		{ value: LibraryLayout.LIST, label: 'List', icon: List }
	];
</script>

<Select.Root type="single" value={sort} onValueChange={(value) => onSort(value as S)}>
	<Select.Trigger size="sm" class="w-40" aria-label="Sort">{labels[sort]}</Select.Trigger>
	<Select.Content>
		{#each sorts as option (option)}
			<Select.Item value={option} label={labels[option]} />
		{/each}
	</Select.Content>
</Select.Root>
<div class="hidden overflow-hidden rounded-md border md:flex" role="group" aria-label="Layout">
	{#each LAYOUTS as option (option.value)}
		<Tooltip.Root>
			<Tooltip.Trigger>
				{#snippet child({ props })}
					<button
						{...props}
						type="button"
						class={cn(
							'flex size-8 items-center justify-center transition-colors hover:bg-muted',
							layout === option.value && 'bg-muted'
						)}
						aria-pressed={layout === option.value}
						aria-label={option.label}
						onclick={() => onLayout(option.value)}
					>
						<option.icon class="size-4" />
					</button>
				{/snippet}
			</Tooltip.Trigger>
			<Tooltip.Content>{option.label}</Tooltip.Content>
		</Tooltip.Root>
	{/each}
</div>
