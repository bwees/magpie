<script lang="ts">
	import { fly } from 'svelte/transition';
	import type { ReleaseDecision } from '$lib/sdk';
	import { formatSize } from '$lib/format';
	import GrabButton from './GrabButton.svelte';
	import { isAccepted, type InteractiveSearch } from './interactive-search.svelte';
	import {
		FEATURE_COLUMNS,
		HEALTH_TEXT_CLASS,
		hasFeature,
		health,
		rejectionText,
		resolutionLabel,
		sourceLabel
	} from './release-facts';
	import { HIDDEN_SEGMENT, type ReleaseFilter } from './release-filter.svelte';
	import { segmentClass } from './segment-colors';

	let {
		search,
		filter,
		release
	}: { search: InteractiveSearch; filter: ReleaseFilter; release: ReleaseDecision } = $props();

	const ENTER_OFFSET_PX = 8;
	const ENTER_DURATION_MS = 300;

	const rejected = $derived(!isAccepted(release));
	const best = $derived(release.release === filter.best);
	const releaseHealth = $derived(health(release));
	const features = $derived(FEATURE_COLUMNS.filter((f) => hasFeature(release, f.column)));
</script>

<li in:fly={{ y: ENTER_OFFSET_PX, duration: ENTER_DURATION_MS }}>
	<div
		role="button"
		tabindex="0"
		class={[
			'flex cursor-pointer items-center gap-3 border-b px-4 py-2.5 hover:bg-muted/50 md:px-6',
			best && 'bg-primary/5',
			rejected && 'opacity-60'
		]}
		data-best={best || undefined}
		onclick={() => filter.select(release)}
		onkeydown={(event) => event.key === 'Enter' && filter.select(release)}
	>
		<div class="min-w-0 flex-1">
			<div class="flex items-center gap-1.5 text-sm font-medium">
				<span
					class="size-2 shrink-0 rounded-full {segmentClass(
						rejected ? HIDDEN_SEGMENT : resolutionLabel(release)
					)}"
				></span>
				<span class="truncate">{resolutionLabel(release)} · {sourceLabel(release)}</span>
			</div>
			<div class="truncate text-xs text-muted-foreground">
				{#if best}<span class="text-primary">Best match · </span>{/if}
				{#if rejected}
					<span class="text-destructive">{rejectionText(release)}</span>
				{:else}
					<span class={HEALTH_TEXT_CLASS[releaseHealth]}>{releaseHealth}</span> · {release.indexer}
				{/if}
			</div>
			{#if features.length > 0}
				<div class="mt-1 flex flex-wrap gap-1 md:hidden">
					{#each features as feature (feature.column)}
						<span class="rounded bg-primary/15 px-1.5 py-px text-[10px] text-primary">
							{feature.label}
						</span>
					{/each}
				</div>
			{/if}
		</div>
		{#each FEATURE_COLUMNS as feature (feature.column)}
			<span class="hidden w-14 justify-center md:flex">
				<span
					class={[
						'size-2.5 rounded-full',
						hasFeature(release, feature.column) ? 'bg-primary' : 'border border-muted-foreground/30'
					]}
					aria-label="{feature.title}: {hasFeature(release, feature.column) ? 'yes' : 'no'}"
				></span>
			</span>
		{/each}
		<span class="w-16 shrink-0 text-right text-sm tabular-nums"
			>{formatSize(release.sizeBytes)}</span
		>
		<span class="hidden w-9 md:block"><GrabButton {search} {release} iconOnly /></span>
	</div>
</li>
