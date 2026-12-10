<script lang="ts">
	import { cn } from '$lib/utils';

	/** A number input of one width with its unit inside the field. */
	let {
		id,
		value = $bindable(),
		unit,
		min,
		max,
		step,
		invalid = false,
		disabled = false
	}: {
		id: string;
		value: number | null;
		unit?: string;
		min?: number;
		max?: number;
		step?: number;
		invalid?: boolean;
		disabled?: boolean;
	} = $props();
</script>

<div
	class={cn(
		'flex h-9 w-36 items-center rounded-md border bg-transparent shadow-xs focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50 dark:bg-input/30',
		invalid && 'border-destructive'
	)}
>
	<input
		{id}
		type="number"
		class="h-full min-w-0 flex-1 bg-transparent px-3 text-right text-sm tabular-nums outline-none"
		{min}
		{max}
		{step}
		{disabled}
		aria-invalid={invalid ? true : undefined}
		bind:value
	/>
	{#if unit}
		<span class="border-l px-2.5 text-xs text-muted-foreground">{unit}</span>
	{/if}
</div>
