<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import FileQuestion from '@lucide/svelte/icons/file-question';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import * as Tabs from '$lib/components/ui/tabs';
	import { SDK_SOURCE } from '$lib/activity/activity-source';
	import Timeline from '$lib/activity/Timeline.svelte';
	import { TitlePipeline } from '$lib/activity/title-pipeline.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import EpisodesTab from '$lib/catalog/EpisodesTab.svelte';
	import TitleHero from '$lib/catalog/TitleHero.svelte';
	import TitleSettings from '$lib/catalog/TitleSettings.svelte';
	import { TIMELINE_COLUMN_QUERY, TitleTab } from '$lib/catalog/layout';
	import FileList from '$lib/library/FileList.svelte';
	import { TitleAccess } from '$lib/library/title-access.svelte';
	import { TitleFiles } from '$lib/library/title-files.svelte';
	import { PageStatus, TitlePage } from '$lib/catalog/title-page.svelte';
	import { TitleActions } from '$lib/catalog/title-actions.svelte';
	import { getLive } from '$lib/live/live-client.svelte';
	import { Route } from '$lib/navigation/nav';
	import ReportIssueDialog from '$lib/requests/ReportIssueDialog.svelte';
	import SeasonRequestDialog from '$lib/requests/SeasonRequestDialog.svelte';
	import InteractiveSearchDialog from '$lib/search/InteractiveSearchDialog.svelte';
	import { getSession } from '$lib/session/session.svelte';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import type { EpisodeCode } from '$lib/activity/run-log';
	import TitleProblems from '$lib/activity/TitleProblems.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';

	/** The parent keys this view on the id, so one view shows one title for its whole life. */
	let { id }: { id: string } = $props();

	const wide = new MediaQuery(TIMELINE_COLUMN_QUERY);
	const live = getLive();
	const session = getSession();

	// svelte-ignore state_referenced_locally
	const title = new TitlePage(id);
	/** The fact strip and the episode rows share one pipeline. */
	// svelte-ignore state_referenced_locally
	const pipeline = new TitlePipeline(id, SDK_SOURCE);
	// svelte-ignore state_referenced_locally
	const files = new TitleFiles(id);
	// svelte-ignore state_referenced_locally
	const access = new TitleAccess(id, session.isAdmin);
	// svelte-ignore state_referenced_locally
	const actions = new TitleActions(id, () => title.title);
	/** The tab the user picked; until then the page opens on its default tab. */
	let picked = $state<TitleTab | undefined>();
	const defaultTab = $derived(title.isSeries ? TitleTab.EPISODES : TitleTab.OVERVIEW);
	const tab = $derived(picked ?? defaultTab);

	const shell = getShell();
	/** The bell links problems here, so the page opens on the fix. */
	const problems = new ProblemsInbox({ list: shell.attention, directory: new TitleDirectory() });
	/** The timeline names episodes by their season and number. */
	const codeOf = (episodeId: string): EpisodeCode | undefined => pipeline.row(episodeId);

	$effect(() => {
		if (title.title) shell.backFallback = title.isSeries ? Route.TV : Route.MOVIES;
	});

	onMount(() => {
		void title.load();
		void access.load();
		return title.watch(live);
	});

	onMount(() => {
		void pipeline.load();
		return pipeline.connect(live);
	});

	onMount(() => {
		void files.load();
		return files.watch(live);
	});

	$effect(() => {
		if (wide.current && picked === TitleTab.TIMELINE) {
			picked = undefined;
		}
	});
</script>

<svelte:head>
	<title>{title.title?.name ?? 'Title'} · Magpie</title>
</svelte:head>

{#if title.status === PageStatus.LOADING}
	<div class="flex flex-col gap-6" aria-busy="true">
		<Skeleton class="h-72 w-full rounded-xl" />
		<Skeleton class="h-9 w-64" />
		<Skeleton class="h-40 w-full" />
	</div>
{:else if title.status === PageStatus.NOT_FOUND}
	<section class="flex min-h-64 flex-col items-center justify-center gap-3 p-8 text-center">
		<FileQuestion class="size-8 text-muted-foreground" />
		<h2 class="type-section">Title not found</h2>
		<p class="type-meta">It may have been removed from Magpie.</p>
		<Button href={Route.HOME} variant="secondary">Go home</Button>
	</section>
{:else if title.status === PageStatus.FAILED || !title.title}
	<LoadError what="this title" detail={title.error} onRetry={() => title.load()} />
{:else}
	<div class="flex flex-col gap-6">
		<TitleHero
			title={title.title}
			{pipeline}
			files={files.files}
			{actions}
			posterUrl={title.posterUrl}
			tint={title.tint}
			manageFiles={access.manageFiles}
			canReportIssues={session.canReportIssues}
			canRequestSeasons={session.canRequestSeasons}
		/>

		{#if session.isAdmin}
			<TitleProblems inbox={problems} titleId={title.id} />
		{/if}

		<div class="grid grid-cols-1 gap-8 lg:grid-cols-[1fr_340px]">
			<Tabs.Root
				value={tab}
				onValueChange={(value) => (picked = value as TitleTab)}
				class="min-w-0"
			>
				<Tabs.List>
					{#if title.isSeries}
						<Tabs.Trigger value={TitleTab.EPISODES}>Episodes</Tabs.Trigger>
					{:else}
						<Tabs.Trigger value={TitleTab.OVERVIEW}>Overview</Tabs.Trigger>
					{/if}
					<Tabs.Trigger value={TitleTab.TIMELINE} class="lg:hidden">Timeline</Tabs.Trigger>
					{#if session.canManageTitle}
						<Tabs.Trigger value={TitleTab.SETTINGS}>Settings</Tabs.Trigger>
					{/if}
				</Tabs.List>
				{#if title.isSeries}
					<Tabs.Content value={TitleTab.EPISODES} class="pt-4">
						<EpisodesTab
							page={title}
							{pipeline}
							{files}
							{actions}
							manageFiles={access.manageFiles}
							canManageTitle={session.canManageTitle}
							canReportIssues={session.canReportIssues}
						/>
					</Tabs.Content>
				{:else}
					<Tabs.Content value={TitleTab.OVERVIEW} class="pt-4">
						<FileList {files} manageFiles={access.manageFiles} />
					</Tabs.Content>
				{/if}
				<Tabs.Content value={TitleTab.TIMELINE} class="pt-4 lg:hidden">
					<Timeline titleId={title.id} {codeOf} canShowSteps={session.isAdmin} />
				</Tabs.Content>
				{#if session.canManageTitle}
					<Tabs.Content value={TitleTab.SETTINGS} class="pt-4">
						<TitleSettings
							page={title}
							onRemoved={() => goto(Route.HOME)}
							onUpgradesChanged={() => files.load()}
						/>
					</Tabs.Content>
				{/if}
			</Tabs.Root>
			<aside class="hidden w-[340px] lg:block">
				<h2 class="type-section mb-3">Timeline</h2>
				<Timeline titleId={title.id} {codeOf} canShowSteps={session.isAdmin} />
			</aside>
		</div>
	</div>

	{#if session.canReportIssues}
		<ReportIssueDialog
			report={actions.report}
			titleName={title.title.name}
			seasons={title.title.seasons}
		/>
	{/if}
	{#if session.canRequestSeasons && title.isSeries}
		<SeasonRequestDialog picker={actions.seasonRequest} titleName={title.title.name} />
	{/if}
	{#if access.manageFiles && actions.interactiveTarget}
		<InteractiveSearchDialog
			bind:open={actions.interactiveOpen}
			target={actions.interactiveTarget}
		/>
	{/if}
{/if}
