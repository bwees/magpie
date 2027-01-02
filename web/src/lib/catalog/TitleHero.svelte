<script lang="ts">
	import { onMount } from 'svelte';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Flag from '@lucide/svelte/icons/flag';
	import ListPlus from '@lucide/svelte/icons/list-plus';
	import Search from '@lucide/svelte/icons/search';
	import TextSearch from '@lucide/svelte/icons/text-search';
	import type { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import RequestedBy from '$lib/requests/RequestedBy.svelte';
	import type { MediaFileResponse, TitleResponse } from '$lib/sdk';
	import { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import FactStrip from './FactStrip.svelte';
	import PosterImage from './PosterImage.svelte';
	import { SearchLabel } from '$lib/search/search-target';
	import type { TitleActions } from './title-actions.svelte';
	import { MediaKind } from './title-page.svelte';

	let {
		title,
		pipeline,
		files,
		actions,
		posterUrl,
		tint,
		manageFiles,
		canReportIssues,
		canRequestSeasons,
		reported
	}: {
		title: TitleResponse;
		pipeline: TitlePipeline;
		files: MediaFileResponse[];
		actions: TitleActions;
		posterUrl?: string;
		tint?: string;
		manageFiles: boolean;
		canReportIssues: boolean;
		canRequestSeasons: boolean;
		/** The title's problems show in the banner below. */
		reported: boolean;
	} = $props();

	/** A dark teal used until the poster colour is known. */
	const DEFAULT_TINT = '24 72 80';
	const META_SEPARATOR = ' · ';

	const background = $derived(
		`linear-gradient(120deg, rgb(${tint ?? DEFAULT_TINT} / 0.6), rgb(${tint ?? DEFAULT_TINT} / 0.2) 55%, var(--card))`
	);
	const outline = 'border-white/30 bg-transparent text-white hover:bg-white/10';

	const profiles = new ProfileOptions();
	const profileName = $derived(profiles.name(title.profileId));
	const isSeries = $derived(title.kind === MediaKind.SERIES);
	const target = $derived({ titleId: title.id, label: title.name });
	const meta = $derived(
		[
			title.year ? String(title.year) : '',
			isSeries && title.seasonCount
				? `${title.seasonCount} ${title.seasonCount === 1 ? 'season' : 'seasons'}`
				: '',
			profileName ? `${profileName} profile` : ''
		]
			.filter(Boolean)
			.join(META_SEPARATOR)
	);

	onMount(() => {
		profiles.load();
	});
</script>

<section class="overflow-hidden rounded-xl border bg-card" style:background-image={background}>
	<div class="flex flex-col gap-4 p-4 text-white md:p-6 lg:flex-row lg:items-center lg:gap-6">
		<div class="flex min-w-0 flex-1 gap-4 md:gap-6">
			<PosterImage
				src={posterUrl}
				alt="{title.name} poster"
				class="w-16 shrink-0 self-start ring-1 ring-white/20 md:w-28"
			/>
			<div class="min-w-0 flex-1">
				<div class="flex flex-wrap items-center gap-2">
					<h1 class="type-page-title">{title.name}</h1>
					{#if isSeries && pipeline.watchableCount > 0}
						<span class="rounded-md bg-status-done/15 px-2 py-0.5 text-xs text-status-done">
							{pipeline.watchableCount} watchable
						</span>
					{/if}
					{#if !title.monitored}
						<span class="rounded-md bg-white/15 px-2 py-0.5 text-xs">Not monitored</span>
					{/if}
				</div>
				{#if meta}
					<p class="mt-1 text-sm text-white/70">{meta}</p>
				{/if}
				{#if title.requestedBy}
					<RequestedBy titleId={title.id} class="mt-1 block text-sm text-white/70" />
				{/if}
				{#if title.overview}
					<p class="mt-2 line-clamp-2 max-w-3xl text-sm text-white/80 md:mt-3 md:line-clamp-none">
						{title.overview}
					</p>
				{/if}
			</div>
		</div>
		{#if manageFiles || canReportIssues || (canRequestSeasons && isSeries)}
			<div class="flex flex-wrap gap-2 lg:shrink-0">
				{#if manageFiles}
					{#if isSeries}
						<Button
							variant="secondary"
							disabled={actions.automatic.isStarting(target)}
							onclick={() => actions.automatic.search(target)}
						>
							<Search />{SearchLabel.AUTOMATIC}
						</Button>
					{:else}
						<DropdownMenu.Root>
							<DropdownMenu.Trigger>
								{#snippet child({ props })}
									<Button {...props} variant="secondary">
										<Search />Find a release<ChevronDown data-icon="inline-end" />
									</Button>
								{/snippet}
							</DropdownMenu.Trigger>
							<DropdownMenu.Content align="end" class="w-auto">
								<DropdownMenu.Item
									disabled={actions.automatic.isStarting(target)}
									onclick={() => actions.automatic.search(target)}
								>
									<Search />{SearchLabel.AUTOMATIC}
								</DropdownMenu.Item>
								<DropdownMenu.Item onclick={() => actions.searchInteractively(target)}>
									<TextSearch />{SearchLabel.INTERACTIVE}
								</DropdownMenu.Item>
							</DropdownMenu.Content>
						</DropdownMenu.Root>
					{/if}
				{/if}
				{#if canRequestSeasons && isSeries}
					<Button variant="secondary" onclick={() => actions.seasonRequest.start()}>
						<ListPlus />Request seasons
					</Button>
				{/if}
				{#if canReportIssues}
					<Button variant="outline" class={outline} onclick={() => actions.reportIssue()}>
						<Flag />Report issue
					</Button>
				{/if}
			</div>
		{/if}
	</div>
	<FactStrip {pipeline} {files} {reported} />
</section>
