<script lang="ts">
	import { cn } from '$lib/utils';
	import { sparkRuns, type SparkPoint } from './sparkline';

	/** A null value is a gap in the samples: the line breaks there. */
	let { values, class: className }: { values: (number | null)[]; class?: string } = $props();

	const WIDTH = 100;
	const HEIGHT = 1;
	/** Keeps a quiet line near the floor instead of stretching noise to full height. */
	const MIN_SCALE_BPS = 1024 ** 2;
	/** The peak sits below the top edge so a steady speed doesn't draw along the border. */
	const HEADROOM = 1.25;
	/** A run needs two points to draw a line. */
	const MIN_RUN_POINTS = 2;

	const runs = $derived(sparkRuns(values).filter((run) => run.length >= MIN_RUN_POINTS));
	const scale = $derived(
		Math.max(MIN_SCALE_BPS, ...runs.flat().map((point) => point.value)) * HEADROOM
	);
	const step = $derived(WIDTH / Math.max(values.length - 1, 1));

	function x(point: SparkPoint): number {
		return point.index * step;
	}

	function line(run: SparkPoint[]): string {
		return run.map((point) => `${x(point)},${HEIGHT - point.value / scale}`).join(' ');
	}

	function area(run: SparkPoint[]): string {
		return `${x(run[0])},${HEIGHT} ${line(run)} ${x(run[run.length - 1])},${HEIGHT}`;
	}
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
	{#each runs as run (run[0].index)}
		<polygon points={area(run)} class="fill-current opacity-15" />
		<polyline
			points={line(run)}
			class="fill-none stroke-current"
			stroke-width="1.5"
			stroke-linejoin="round"
			vector-effect="non-scaling-stroke"
		/>
	{/each}
</svg>
