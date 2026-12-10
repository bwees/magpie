<script lang="ts">
	import type { Snippet } from 'svelte';
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { StatusStage } from '$lib/components/status';
	import { cn } from '$lib/utils';
	import { ImageWidth, sizedImage, titlePath } from './images';
	import type { PosterStatus } from './library-status';
	import PosterImage from './PosterImage.svelte';

	/**
	 * A poster on the Movies and TV grids: one status icon at the right end of the title row, in the
	 * same place on every card. Home keeps PosterCard.
	 */
	let {
		titleId,
		name,
		poster,
		status,
		meta,
		below
	}: {
		titleId: string;
		name: string;
		poster: string | null | undefined;
		status?: PosterStatus;
		/** The muted lines under the title row. */
		meta?: Snippet;
		/** A bar between the poster and the title row, such as the episode coverage. */
		below?: Snippet;
	} = $props();

	const FULL_PERCENT = 100;

	const missing = $derived(status?.stage === StatusStage.MISSING);
	const percent = $derived(
		status?.percent === undefined ? undefined : Math.min(status.percent, FULL_PERCENT)
	);
</script>

<div class="group relative flex min-w-0 flex-col text-left">
	<div class="relative overflow-hidden rounded-lg">
		<PosterImage
			src={sizedImage(poster, ImageWidth.CARD)}
			alt=""
			class={cn('transition group-hover:scale-[1.02]', missing && 'opacity-45 saturate-50')}
		/>
		{#if percent !== undefined}
			<div
				class="absolute inset-x-0 bottom-0 h-1 bg-black/50"
				role="progressbar"
				aria-label="Download progress of {name}"
				aria-valuemin={0}
				aria-valuemax={FULL_PERCENT}
				aria-valuenow={percent}
			>
				<div class="h-full bg-status-acquiring" style:width="{percent}%"></div>
			</div>
		{/if}
	</div>
	{#if below}<div class="mt-2">{@render below()}</div>{/if}
	<div class="mt-2 flex min-w-0 items-center gap-2">
		<a
			href={titlePath(titleId)}
			class="type-row min-w-0 flex-1 truncate after:absolute after:inset-0 hover:underline"
			title={name}
		>
			{name}
		</a>
		{#if status}
			<StatusIcon stage={status.stage} label={status.label} class="relative z-10" />
		{/if}
	</div>
	{#if meta}
		<div class="type-meta tabular-nums">{@render meta()}</div>
	{/if}
</div>
