<script lang="ts">
	import { cn } from '$lib/utils';

	let { values, class: className }: { values: number[]; class?: string } = $props();

	const WIDTH = 100;
	const HEIGHT = 1;
	/** Keeps a quiet line near the floor instead of stretching noise to full height. */
	const MIN_SCALE_BPS = 1024 ** 2;
	/** The peak sits below the top edge so a steady speed doesn't draw along the border. */
	const HEADROOM = 1.25;

	const scale = $derived(Math.max(MIN_SCALE_BPS, ...values) * HEADROOM);
	const step = $derived(WIDTH / Math.max(values.length - 1, 1));
	const line = $derived(
		values.map((value, i) => `${i * step},${HEIGHT - value / scale}`).join(' ')
	);
	const area = $derived(`0,${HEIGHT} ${line} ${WIDTH},${HEIGHT}`);
</script>

<svg
	viewBox="0 0 {WIDTH} {HEIGHT}"
	preserveAspectRatio="none"
	data-slot="sparkline"
	class={cn('overflow-visible', className)}
	aria-hidden="true"
>
	<line
		x1="0"
		y1={HEIGHT}
		x2={WIDTH}
		y2={HEIGHT}
		class="stroke-border"
		stroke-width="1"
		vector-effect="non-scaling-stroke"
	/>
	{#if values.length > 1}
		<polygon points={area} class="fill-current opacity-15" />
		<polyline
			points={line}
			class="fill-none stroke-current"
			stroke-width="1.5"
			stroke-linejoin="round"
			vector-effect="non-scaling-stroke"
		/>
	{/if}
</svg>
