<script lang="ts">
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { STAGE_STYLES, TONE_DOT } from '$lib/components/status';
	import { seriesStatus } from '$lib/catalog/library-status';
	import { cn } from '$lib/utils';
	import { episodeCoverage, type SeriesRow } from './tv-page.svelte';

	/** The share of wanted episodes with a file, in the series' status colour. */
	let {
		row,
		loading,
		class: className
	}: { row: SeriesRow; loading: boolean; class?: string } = $props();

	const FULL_PERCENT = 100;

	const counts = $derived(episodeCoverage(row));
	const status = $derived(seriesStatus(row.coverage));
	const percent = $derived(
		counts.wanted > 0 ? Math.min((counts.have / counts.wanted) * FULL_PERCENT, FULL_PERCENT) : 0
	);
</script>

{#if loading}
	<Skeleton class={cn('h-1 w-full', className)} />
{:else if status}
	<div
		class={cn('h-1 overflow-hidden rounded-full bg-muted', className)}
		role="progressbar"
		aria-label="Episodes of {row.title.name} with a file"
		aria-valuemin={0}
		aria-valuemax={FULL_PERCENT}
		aria-valuenow={Math.round(percent)}
	>
		<div
			class={cn('h-full rounded-full', TONE_DOT[STAGE_STYLES[status.stage].tone])}
			style:width="{percent}%"
		></div>
	</div>
{:else}
	<div class={cn('h-1 rounded-full bg-muted', className)}></div>
{/if}
