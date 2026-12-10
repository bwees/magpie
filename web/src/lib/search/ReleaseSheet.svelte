<script lang="ts">
	import * as Sheet from '$lib/components/ui/sheet';
	import { IsMobile } from '$lib/hooks/is-mobile.svelte';
	import { formatSince } from '$lib/settings/indexers/indexer-settings';
	import { formatSize } from '$lib/format';
	import GrabButton from './GrabButton.svelte';
	import type { InteractiveSearch } from './interactive-search.svelte';
	import {
		FEATURE_COLUMNS,
		HEALTH_TEXT_CLASS,
		hasFeature,
		health,
		rejectionText,
		resolutionLabel,
		sourceLabel
	} from './release-facts';
	import type { ReleaseFilter } from './release-filter.svelte';

	let { search, filter }: { search: InteractiveSearch; filter: ReleaseFilter } = $props();

	const isMobile = new IsMobile();
	const release = $derived(filter.selected);
</script>

<Sheet.Root open={release !== undefined} onOpenChange={(open) => !open && filter.deselect()}>
	<Sheet.Content
		side={isMobile.current ? 'bottom' : 'right'}
		class="max-h-[85dvh] gap-0 overflow-y-auto p-5 pb-[calc(env(safe-area-inset-bottom)+20px)] md:max-h-none md:w-[420px] md:max-w-[420px]"
	>
		{#if release}
			{@const releaseHealth = health(release)}
			{@const reasons = rejectionText(release)}
			<Sheet.Title class="pr-8 text-lg">
				{resolutionLabel(release)} · {sourceLabel(release)}
			</Sheet.Title>
			<Sheet.Description class="text-sm">
				{formatSize(release.sizeBytes)} ·
				<span class={HEALTH_TEXT_CLASS[releaseHealth]}>{release.seeders} seeders</span>
				· {release.indexer} · {formatSince(release.publishedAt, new Date())}
			</Sheet.Description>

			<div class="mt-4 flex flex-col gap-4 text-sm">
				{#if reasons}
					<div class="rounded-md bg-destructive/10 p-3 text-destructive">
						<div class="font-medium">Rejected by your profile</div>
						<div class="text-xs">{reasons}</div>
					</div>
				{/if}

				<ul class="grid grid-cols-2 gap-x-4 gap-y-1.5">
					{#each FEATURE_COLUMNS as feature (feature.column)}
						{@const has = hasFeature(release, feature.column)}
						<li class={['flex items-center gap-2', !has && 'text-muted-foreground']}>
							<span
								class={[
									'size-2.5 rounded-full',
									has ? 'bg-primary' : 'border border-muted-foreground/30'
								]}
							></span>
							{feature.title}
						</li>
					{/each}
				</ul>

				{#if (release.formats ?? []).length > 0}
					<div>
						<div class="mb-1 text-xs text-muted-foreground">Matched custom formats</div>
						<div class="flex flex-wrap gap-1">
							{#each release.formats ?? [] as format (format)}
								<span
									class={[
										'rounded px-1.5 py-px text-[11px]',
										search.isPenalized(format)
											? 'bg-destructive/20 text-destructive'
											: 'bg-primary/15 text-primary'
									]}>{format}</span
								>
							{/each}
						</div>
					</div>
				{/if}

				<div>
					<div class="mb-1 text-xs text-muted-foreground">Release name</div>
					<div class="rounded bg-muted p-2 font-mono text-xs break-all">{release.name}</div>
				</div>

				<GrabButton {search} {release} class="w-full" />
			</div>
		{/if}
	</Sheet.Content>
</Sheet.Root>
