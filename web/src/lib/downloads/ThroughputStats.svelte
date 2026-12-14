<script lang="ts">
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import type { Component } from 'svelte';
	import { StatusTone, TONE_TEXT } from '$lib/components/status';
	import { formatClockTime, formatSpeed } from '$lib/format';
	import { cn } from '$lib/utils';
	import Sparkline from './Sparkline.svelte';
	import type { Throughput } from './throughput.svelte';

	/** The speed charts of every torrent, at the top of the Downloads card. */
	let { throughput }: { throughput: Throughput } = $props();

	const MINUTE_SECONDS = 60;
	/** A line needs two samples. */
	const MIN_SAMPLES = 2;

	interface Stat {
		label: string;
		icon: Component;
		bps: number | null | undefined;
		values: (number | null)[];
		peak: number;
		color: string;
	}

	const stats: Stat[] = $derived([
		{
			label: 'Download',
			icon: ArrowDown,
			bps: throughput.current?.downBps,
			values: throughput.down,
			peak: throughput.peakDown,
			color: TONE_TEXT[StatusTone.ACQUIRING]
		},
		{
			label: 'Upload',
			icon: ArrowUp,
			bps: throughput.current?.upBps,
			values: throughput.up,
			peak: throughput.peakUp,
			color: 'text-muted-foreground'
		}
	]);

	const period = $derived.by(() => {
		const seconds = throughput.periodSeconds;
		if (seconds < MINUTE_SECONDS) return `${seconds} sec`;
		return `${Math.floor(seconds / MINUTE_SECONDS)} min ${seconds % MINUTE_SECONDS} sec`;
	});
	const lastSample = $derived(throughput.lastSampleAt);
</script>

<div class="grid gap-2 px-3 py-3 sm:px-4" data-slot="throughput">
	<div class="type-meta flex flex-wrap items-center justify-between gap-x-3">
		<span class="font-medium text-foreground">All downloads</span>
		{#if throughput.paused && lastSample !== undefined}
			<span class={TONE_TEXT[StatusTone.WAITING]} role="status">
				Live updates paused · last sample {formatClockTime(new Date(lastSample).toISOString())}
			</span>
		{:else if throughput.periodSeconds > 0}
			<span>Last {period}</span>
		{/if}
	</div>
	<dl class="grid grid-cols-2 gap-3 sm:gap-6">
		{#each stats as stat (stat.label)}
			<div class="grid min-w-0 grid-cols-[1fr_auto] items-center gap-x-2">
				<dt class="type-meta flex min-w-0 items-center gap-1.5">
					<stat.icon class={cn('size-3.5 shrink-0', stat.color)} aria-hidden="true" />
					{stat.label}
				</dt>
				<dd class="text-sm font-semibold tabular-nums">
					{formatSpeed(stat.bps ?? undefined)}
				</dd>
				{#if stat.values.length >= MIN_SAMPLES}
					<dd class="col-span-2 mt-1 min-w-0">
						<Sparkline values={stat.values} class={cn('h-8 w-full', stat.color)} />
						<span class="mt-1 block text-xs text-muted-foreground tabular-nums">
							Peak {formatSpeed(stat.peak)}
						</span>
					</dd>
				{/if}
			</div>
		{/each}
	</dl>
</div>
