<script lang="ts">
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { STAGE_STYLES, StatusSize, TONE_TEXT, type StatusStage } from '$lib/components/status';
	import type { PipelineRowResponse } from '$lib/sdk';
	import { sharedRelease, stepDetails } from './title-status';

	/**
	 * One status icon for a movie, episode or season. Hover, tap or click opens the step details of the
	 * row; a season has no single row, so it shows only its label.
	 */
	let {
		stage,
		label,
		name,
		row,
		size = StatusSize.DEFAULT
	}: {
		stage: StatusStage;
		/** "Downloading 42%". */
		label: string;
		/** What the icon is for, "S04E02". It starts the screen reader text. */
		name: string;
		row?: PipelineRowResponse;
		size?: StatusSize;
	} = $props();

	const steps = $derived(row ? stepDetails(row) : []);
	const release = $derived(row ? sharedRelease(row) : undefined);
</script>

<StatusIcon {stage} label="{name}: {label}" {size}>
	{#snippet detail()}
		{#if row}
			<ol class="mt-2 grid w-64 gap-2 border-t pt-2" aria-label="{name} steps">
				{#each steps as step (step.name)}
					<li class="grid gap-0.5">
						<div class="flex items-center justify-between gap-3">
							<span class="type-row text-foreground">{step.label}</span>
							<span class={TONE_TEXT[STAGE_STYLES[step.stage].tone]}>{step.stateLabel}</span>
						</div>
						{#if step.at}
							<RelativeTime at={step.at} />
						{/if}
						{#if step.reason}
							<p class="text-foreground">{step.reason}</p>
						{/if}
						{#if step.agentId}
							<p>Agent {step.agentId}</p>
						{/if}
						{#if step.release && !release}
							<p class="font-mono break-all">{step.release}</p>
						{/if}
					</li>
				{/each}
			</ol>
			{#if release}
				<div class="mt-2 border-t pt-2">
					<p>Release</p>
					<p class="font-mono break-all text-foreground">{release}</p>
				</div>
			{/if}
		{/if}
	{/snippet}
</StatusIcon>
