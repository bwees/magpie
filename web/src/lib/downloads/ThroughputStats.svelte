<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import type { Component } from 'svelte';
	import { formatSpeed } from './downloads';
	import Sparkline from './Sparkline.svelte';
	import type { Throughput } from './throughput.svelte';

	let { throughput }: { throughput: Throughput } = $props();

	interface Stat {
		label: string;
		icon: Component;
		bps: number | undefined;
		values: number[];
		color: string;
	}

	const stats: Stat[] = $derived([
		{
			label: 'Download',
			icon: ArrowDown,
			bps: throughput.current?.downBps,
			values: throughput.down,
			color: 'text-primary'
		},
		{
			label: 'Upload',
			icon: ArrowUp,
			bps: throughput.current?.upBps,
			values: throughput.up,
			color: 'text-chart-2'
		}
	]);
</script>

<section aria-labelledby="throughput">
	<h2 id="throughput" class="mb-3 text-sm font-semibold">Throughput</h2>
	<dl class="flex flex-col divide-y rounded-xl border">
		{#each stats as stat (stat.label)}
			<div class="flex items-center gap-3 px-3 py-2">
				<dt class="sr-only">{stat.label}</dt>
				<dd class="flex w-28 shrink-0 items-center gap-1.5 text-sm font-semibold tabular-nums">
					<stat.icon class="size-3.5 {stat.color}" aria-hidden="true" />
					{stat.bps === undefined ? '—' : formatSpeed(stat.bps)}
				</dd>
				<Sparkline values={stat.values} class="h-6 min-w-0 flex-1 {stat.color}" />
			</div>
		{/each}
	</dl>
</section>
