<script lang="ts">
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import type { StatusStage } from '$lib/components/status';
	import type { MediaFileResponse, PipelineRowResponse } from '$lib/sdk';
	import StepDetails from './StepDetails.svelte';
	import { stepsExplain } from './title-status';

	/**
	 * One status icon for an episode or season. Hover, tap or click opens the steps of the row, or the
	 * label when the steps do not explain it. A season has no single row, so it shows its label.
	 */
	let {
		stage,
		label,
		name,
		row,
		files = []
	}: {
		stage: StatusStage;
		/** "Downloading 42%". */
		label: string;
		/** What the icon is for, "S04E02". It starts the screen reader text. */
		name: string;
		row?: PipelineRowResponse;
		files?: MediaFileResponse[];
	} = $props();
</script>

{#snippet detail()}
	{#if row}<StepDetails {row} {files} {name} />{/if}
{/snippet}

<StatusIcon {stage} {label} {name} detail={row && stepsExplain(row) ? detail : undefined} />
