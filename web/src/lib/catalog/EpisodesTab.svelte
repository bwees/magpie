<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Flag from '@lucide/svelte/icons/flag';
	import Search from '@lucide/svelte/icons/search';
	import TextSearch from '@lucide/svelte/icons/text-search';
	import { LoadStatus } from '$lib/load-status';
	import type { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { STAGE_STYLES, StatusStage, TONE_TEXT } from '$lib/components/status';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import * as Tooltip from '$lib/components/ui/tooltip';
	import FileList from '$lib/library/FileList.svelte';
	import type { TitleFiles } from '$lib/library/title-files.svelte';
	import type { EpisodeResponse, MediaFileResponse, SeasonResponse } from '$lib/sdk';
	import type { SearchTarget } from '$lib/search/search-target';
	import { cn } from '$lib/utils';
	import { airDateLabel, episodeCode, newestSeasonsFirst, seasonLabel } from './episodes';
	import { EpisodeList } from './episode-list.svelte';
	import PipelineStatusIcon from './PipelineStatusIcon.svelte';
	import RowMenu from './RowMenu.svelte';
	import { SearchLabel } from '$lib/search/search-target';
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

	function target(episodes: EpisodeResponse[], name: string): SearchTarget {
		return {
			titleId: page.id,
			episodeIds: episodes.map((episode) => episode.id),
			label: `${titleName} ${name}`
		};
	}

	/** On a phone, a season puts its name on the first line and the facts with the status on the second. */
	const ROW =
		'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1 px-2 py-2 sm:flex sm:px-3';
	const TOGGLE = 'flex min-w-0 items-center gap-2 text-left sm:flex-1';
	const FACTS = 'col-start-1 flex min-w-0 items-center gap-2 pl-6 sm:justify-end sm:pl-0';
	const MENU = 'col-start-2 row-span-2 row-start-1';
	const AIR_DATE = 'shrink-0 text-xs text-muted-foreground/75 tabular-nums sm:w-24';
	const STATUS_TEXT = 'min-w-0 truncate text-xs sm:w-36 sm:shrink-0 sm:text-right';
	const CHEVRON = 'size-4 shrink-0 text-muted-foreground transition-transform';
</script>

{#snippet searchItems(target: SearchTarget)}
	<DropdownMenu.Item
		disabled={actions.automatic.isStarting(target)}
		onclick={() => actions.automatic.search(target)}
	>
		<Search />{SearchLabel.AUTOMATIC}
	</DropdownMenu.Item>
	<DropdownMenu.Item onclick={() => actions.searchInteractively(target)}>
		<TextSearch />{SearchLabel.INTERACTIVE}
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
							<div class={FACTS}>
								<span class="type-meta truncate">{fileFacts(seasonFiles(season))}</span>
								{#if loading}
									<Skeleton class="h-5 w-24" />
								{:else if season.episodes.length > 0}
									<span class="type-meta ml-auto shrink-0 tabular-nums sm:ml-4"
										>{summary.label}</span
									>
									<PipelineStatusIcon stage={summary.stage} label={summary.label} name={label} />
								{/if}
							</div>
							{#if (manageFiles && season.episodes.length > 0) || canManageTitle}
								<RowMenu label="Actions for {label}" class={MENU}>
									{#if manageFiles && season.episodes.length > 0}
										{@render searchItems(target(season.episodes, label))}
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
											<div class="flex items-center gap-2 py-2 pr-2 pl-4 sm:pr-3 sm:pl-6">
												<button
													type="button"
													class={cn(TOGGLE, 'flex-1')}
													aria-expanded={expanded}
													aria-label="Files of {code}"
													onclick={() => list.toggleEpisode(episode.id)}
												>
													<ChevronRight class={cn(CHEVRON, expanded && 'rotate-90')} />
													<span class="type-meta w-5 shrink-0 tabular-nums">{episode.number}</span>
													<span class="grid min-w-0 flex-1 sm:flex sm:items-center sm:gap-6">
														<span class="type-row truncate sm:flex-1">{episode.name || 'TBA'}</span>
														<span class="flex min-w-0 items-center gap-2 sm:contents">
															<span class={AIR_DATE}>{airDateLabel(episode.airDate)}</span>
															<span
																class={cn(STATUS_TEXT, TONE_TEXT[STAGE_STYLES[status.stage].tone])}
															>
																{status.stage === StatusStage.AVAILABLE || loading
																	? ''
																	: status.label}
															</span>
														</span>
													</span>
												</button>
												{#if loading}
													<Skeleton class="size-5 rounded-full sm:size-6" />
												{:else}
													<PipelineStatusIcon
														stage={status.stage}
														label={status.label}
														name={code}
														row={pipeline.row(episode.id)}
														files={episodeFiles}
													/>
												{/if}
												{#if manageFiles || canManageTitle || canReportIssues}
													<RowMenu label="Actions for {code}">
														{#if manageFiles}
															{@render searchItems(target([episode], code))}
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
