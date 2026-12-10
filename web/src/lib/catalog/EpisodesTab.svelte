<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Flag from '@lucide/svelte/icons/flag';
	import Search from '@lucide/svelte/icons/search';
	import TextSearch from '@lucide/svelte/icons/text-search';
	import { LoadStatus } from '$lib/activity/activity-source';
	import type { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import * as Tooltip from '$lib/components/ui/tooltip';
	import FileList from '$lib/library/FileList.svelte';
	import type { TitleFiles } from '$lib/library/title-files.svelte';
	import type { EpisodeResponse, MediaFileResponse, SeasonResponse } from '$lib/sdk';
	import type { SearchTarget } from '$lib/search/search-target';
	import { cn } from '$lib/utils';
	import { episodeCode, newestSeasonsFirst, seasonLabel } from './episodes';
	import { EpisodeList } from './episode-list.svelte';
	import PipelineStatusIcon from './PipelineStatusIcon.svelte';
	import RowMenu from './RowMenu.svelte';
	import type { TitleActions } from './title-actions.svelte';
	import { fileFacts } from './title-facts';
	import type { TitlePage } from './title-page.svelte';
	import { seasonStatus } from './title-status';

	let {
		page,
		pipeline,
		files,
		actions,
		manageFiles,
		canManageTitle,
		canReportIssues
	}: {
		page: TitlePage;
		pipeline: TitlePipeline;
		files: TitleFiles;
		actions: TitleActions;
		manageFiles: boolean;
		canManageTitle: boolean;
		canReportIssues: boolean;
	} = $props();

	const list = new EpisodeList();
	const seasons = $derived(newestSeasonsFirst(page.title?.seasons ?? []));
	const titleName = $derived(page.title?.name ?? '');
	const loading = $derived(pipeline.block.status === LoadStatus.LOADING);

	$effect(() => {
		list.openNewest(seasons.map((season) => season.number));
	});

	function facts(episode: EpisodeResponse) {
		return { released: episode.released, monitored: episode.monitored };
	}

	function seasonFiles(season: SeasonResponse): MediaFileResponse[] {
		const ids = new Set(season.episodes.map((episode) => episode.id));
		return files.files.filter((file) => file.episodes.some((ref) => ids.has(ref.episode)));
	}

	function seasonTarget(season: SeasonResponse): SearchTarget {
		return {
			titleId: page.id,
			episodeIds: season.episodes.map((episode) => episode.id),
			label: `${titleName} ${seasonLabel(season.number)}`
		};
	}

	function episodeTarget(episode: EpisodeResponse): SearchTarget {
		return {
			titleId: page.id,
			episodeIds: [episode.id],
			label: `${titleName} ${episodeCode(episode.season, episode.number)}`
		};
	}

	/** A phone puts the name on the first line and the facts with the status on the second. */
	const ROW =
		'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 px-2 py-2 sm:flex sm:px-3';
	const TOGGLE = 'flex min-w-0 items-center gap-2 text-left sm:flex-1';
	const FACTS = 'col-start-1 flex min-w-0 items-center gap-2 sm:justify-end';
	const MENU = 'col-start-2 row-span-2 row-start-1';
	const CHEVRON = 'size-4 shrink-0 text-muted-foreground transition-transform';
</script>

{#snippet searchItems(target: SearchTarget)}
	<DropdownMenu.Item
		disabled={actions.automatic.isStarting(target)}
		onclick={() => actions.automatic.search(target)}
	>
		<Search />Search automatically
	</DropdownMenu.Item>
	<DropdownMenu.Item onclick={() => actions.searchInteractively(target)}>
		<TextSearch />Interactive search
	</DropdownMenu.Item>
{/snippet}

{#if page.title}
	<Tooltip.Provider>
		{#if seasons.length === 0}
			<EmptyState>TMDB lists no seasons for this series yet.</EmptyState>
		{:else}
			<div class="divide-y overflow-hidden rounded-xl border bg-card" aria-label="Seasons">
				{#each seasons as season (season.number)}
					{@const label = seasonLabel(season.number)}
					{@const open = list.isSeasonOpen(season.number)}
					{@const statuses = season.episodes.map((episode) =>
						pipeline.episodeStatus(episode.id, facts(episode))
					)}
					{@const summary = seasonStatus(statuses)}
					{@const seasonFacts = fileFacts(
						seasonFiles(season),
						season.episodes.map((episode) => pipeline.row(episode.id))
					)}
					<section aria-label={label}>
						<div class={cn(ROW, 'bg-muted/30')}>
							<button
								type="button"
								class={TOGGLE}
								aria-expanded={open}
								onclick={() => list.toggleSeason(season.number)}
							>
								<ChevronRight class={cn(CHEVRON, open && 'rotate-90')} />
								<span class="type-section">{label}</span>
							</button>
							<div class={cn(FACTS, 'pl-6 sm:pl-0')}>
								<span class="type-meta truncate">{seasonFacts}</span>
								{#if loading}
									<Skeleton class="h-5 w-24" />
								{:else if season.episodes.length > 0}
									<span class="flex shrink-0 items-center gap-1.5">
										<PipelineStatusIcon stage={summary.stage} label={summary.label} name={label} />
										<span class="type-meta tabular-nums">{summary.label}</span>
									</span>
								{/if}
							</div>
							{#if (manageFiles && season.episodes.length > 0) || canManageTitle}
								<RowMenu label="Actions for {label}" class={MENU}>
									{#if manageFiles && season.episodes.length > 0}
										{@render searchItems(seasonTarget(season))}
									{/if}
									{#if canManageTitle}
										<DropdownMenu.CheckboxItem
											checked={season.monitored}
											onCheckedChange={(checked) => page.setSeasonMonitored(season.number, checked)}
										>
											Monitored
										</DropdownMenu.CheckboxItem>
									{/if}
								</RowMenu>
							{/if}
						</div>
						{#if open}
							{#if season.episodes.length === 0}
								<p class="type-meta border-t px-4 py-3">No episodes announced yet.</p>
							{:else}
								<ul class="divide-y border-t">
									{#each season.episodes as episode, index (episode.id)}
										{@const code = episodeCode(season.number, episode.number)}
										{@const status = statuses[index]}
										{@const expanded = list.isEpisodeOpen(episode.id)}
										{@const episodeFiles = files.forEpisode(episode.id)}
										<li>
											<div class={cn(ROW, 'pl-4 sm:pl-6')}>
												<button
													type="button"
													class={TOGGLE}
													aria-expanded={expanded}
													aria-label="Files of {code}"
													onclick={() => list.toggleEpisode(episode.id)}
												>
													<ChevronRight class={cn(CHEVRON, expanded && 'rotate-90')} />
													<span class="type-meta w-5 shrink-0 tabular-nums">{episode.number}</span>
													<span class="type-row truncate">{episode.name || 'TBA'}</span>
												</button>
												<div class={cn(FACTS, 'pl-13 sm:pl-0')}>
													<span class="type-meta truncate">
														{fileFacts(episodeFiles, pipeline.row(episode.id))}
													</span>
													{#if loading}
														<Skeleton class="size-6 rounded-full" />
													{:else}
														<PipelineStatusIcon
															stage={status.stage}
															label={status.label}
															name={code}
															row={pipeline.row(episode.id)}
														/>
													{/if}
												</div>
												{#if manageFiles || canManageTitle || canReportIssues}
													<RowMenu label="Actions for {code}" class={MENU}>
														{#if manageFiles}
															{@render searchItems(episodeTarget(episode))}
														{/if}
														{#if canManageTitle}
															<DropdownMenu.CheckboxItem
																checked={episode.monitored}
																onCheckedChange={(checked) =>
																	page.setEpisodeMonitored(episode.id, checked)}
															>
																Monitored
															</DropdownMenu.CheckboxItem>
														{/if}
														{#if canReportIssues}
															<DropdownMenu.Item onclick={() => actions.reportIssue(episode.id)}>
																<Flag />Report issue
															</DropdownMenu.Item>
														{/if}
													</RowMenu>
												{/if}
											</div>
											{#if expanded}
												<div class="grid gap-3 bg-muted/20 px-4 py-3 sm:pl-14">
													<FileList {files} list={episodeFiles} {manageFiles} />
													{#if canReportIssues}
														<div>
															<Button
																size="sm"
																variant="outline"
																onclick={() => actions.reportIssue(episode.id)}
															>
																<Flag />Report an issue with {code}
															</Button>
														</div>
													{/if}
												</div>
											{/if}
										</li>
									{/each}
								</ul>
							{/if}
						{/if}
					</section>
				{/each}
			</div>
		{/if}
	</Tooltip.Provider>
{/if}
