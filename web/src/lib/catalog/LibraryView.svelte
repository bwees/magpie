<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Search from '@lucide/svelte/icons/search';
	import LoadError from '$lib/components/LoadError.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import * as Tabs from '$lib/components/ui/tabs';
	import { formatSize } from '$lib/format';
	import { LoadStatus } from '$lib/load-status';
	import { getLive } from '$lib/live/live-client.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import AddFirstTitles from './AddFirstTitles.svelte';
	import { titlePath } from './images';
	import {
		KIND_LABELS,
		LibraryKind,
		LibrarySort,
		SORT_LABELS,
		libraryPath,
		libraryQueryFrom
	} from './library-query';
	import type { LibraryEntry } from './library-page.svelte';
	import { POSTER_GRID } from './layout';
	import LibraryPosterCard from './LibraryPosterCard.svelte';
	import PosterGridSkeleton from './PosterGridSkeleton.svelte';

	const KINDS = Object.values(LibraryKind);
	const SORTS = Object.values(LibrarySort);
	const ENTER = 'Enter';
	const NO_YEAR = '—';
	const MISSING = 'Missing';

	const shell = getShell();
	const library = shell.library;
	library.show(libraryQueryFrom(page.url.searchParams));

	onMount(() => {
		void library.load();
		return library.watch(getLive());
	});

	/** Keeps the view in the link, so Back from a title returns to it. */
	function syncUrl(): void {
		void goto(libraryPath(library.query), {
			replaceState: true,
			keepFocus: true,
			noScroll: true
		});
	}

	function showAll(): void {
		library.showAll();
		syncUrl();
	}

	function jumpTo(titleId: string): void {
		document.getElementById(titleId)?.scrollIntoView();
	}

	/** A finger slides over the letters, as on a phone's contact list. */
	function slide(event: PointerEvent & { currentTarget: HTMLElement }): void {
		if (event.buttons === 0) return;
		const { left, width } = event.currentTarget.getBoundingClientRect();
		const target = document.elementFromPoint(left + width / 2, event.clientY);
		if (target instanceof HTMLButtonElement) target.click();
	}
</script>

{#snippet sortValue({ title, sizeBytes, next }: LibraryEntry)}
	{#if library.sort === LibrarySort.ADDED}
		<RelativeTime at={title.addedAt} />
	{:else if library.sort === LibrarySort.NEXT && next}
		<RelativeTime at={next} />
	{:else if library.sort === LibrarySort.SIZE && sizeBytes > 0}
		{formatSize(sizeBytes)}
	{:else}
		{title.year || NO_YEAR}
	{/if}
{/snippet}

<header class="mb-5 flex flex-wrap items-center gap-x-4 gap-y-3">
	<h1 class="type-page-title">{NAV_ITEMS.LIBRARY.label}</h1>
	{#if !library.titles.empty && library.titles.status !== LoadStatus.ERROR}
		<Tabs.Root bind:value={library.kind} onValueChange={syncUrl} class="max-sm:ml-auto">
			<Tabs.List aria-label="Kind">
				{#each KINDS as kind (kind)}
					<Tabs.Trigger value={kind}>
						{KIND_LABELS[kind]}
						{#if library.titles.ready}
							<span class="hidden text-muted-foreground tabular-nums sm:inline"
								>{library.count(kind)}</span
							>
						{/if}
					</Tabs.Trigger>
				{/each}
			</Tabs.List>
		</Tabs.Root>
		<div class="flex w-full min-w-0 items-center gap-2 xl:ml-auto xl:w-auto">
			<div class="relative min-w-0 flex-1 xl:w-56">
				<Search
					class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
					aria-hidden="true"
				/>
				<Input
					type="search"
					class="pl-8"
					placeholder="Find"
					aria-label="Find in your library"
					autocomplete="off"
					bind:value={library.find}
					oninput={syncUrl}
					onkeydown={(event) => {
						if (event.key === ENTER && library.best) void goto(titlePath(library.best.title.id));
					}}
				/>
			</div>
			<Button
				variant={library.missingOnly ? 'default' : 'outline'}
				aria-pressed={library.missingOnly}
				disabled={library.missing === 0 && !library.missingOnly}
				onclick={() => {
					library.missingOnly = !library.missingOnly;
					syncUrl();
				}}
			>
				{MISSING} <span class="tabular-nums opacity-70">{library.missing}</span>
			</Button>
			<Select.Root type="single" bind:value={library.sort} onValueChange={syncUrl}>
				<Select.Trigger class="w-28 sm:w-40" aria-label="Sort">
					<span class="truncate">{SORT_LABELS[library.sort]}</span>
				</Select.Trigger>
				<Select.Content>
					{#each SORTS as sort (sort)}
						<Select.Item value={sort} label={SORT_LABELS[sort]} />
					{/each}
				</Select.Content>
			</Select.Root>
		</div>
	{/if}
</header>

{#if library.titles.empty}
	<AddFirstTitles />
{:else}
	<LoadState block={library.titles} what="your library" empty="" onRetry={() => library.load()}>
		{#snippet skeleton()}<PosterGridSkeleton />{/snippet}
		{#if library.detailsError}
			<LoadError
				what="the status of your titles"
				detail={library.detailsError}
				onRetry={() => library.loadDetails()}
				class="mb-4"
			/>
		{/if}

		{#if library.shown.length === 0}
			<p class="type-meta mb-3">
				{library.elsewhere > 0
					? `No match in ${library.missingOnly ? MISSING : KIND_LABELS[library.kind]}.`
					: 'No title in your library matches.'}
			</p>
			{#if library.elsewhere > 0}
				<Button onclick={showAll}>
					Show {library.elsewhere} in {KIND_LABELS[LibraryKind.ALL]}
				</Button>
			{/if}
			{#if library.find}
				<Button variant="outline" onclick={() => shell.search.type(library.find)}>
					Search TMDB
				</Button>
			{/if}
		{:else}
			<div class="flex gap-2">
				<ul class={['min-w-0 flex-1 content-start', POSTER_GRID]}>
					{#each library.shown as entry (entry.title.id)}
						<li id={entry.title.id} class="min-w-0 scroll-mt-18">
							<LibraryPosterCard
								titleId={entry.title.id}
								name={entry.title.name}
								poster={entry.title.images.poster}
								status={entry.status}
							>
								{#snippet meta()}
									<p class="truncate">{@render sortValue(entry)}</p>
									<p class="min-h-lh truncate">{entry.facts}</p>
								{/snippet}
							</LibraryPosterCard>
						</li>
					{/each}
				</ul>
				{#if library.letters.length > 0}
					<nav
						aria-label="Letters"
						class="sticky top-16 -mr-3 flex h-[calc(100dvh-15.5rem)] touch-none flex-col self-start md:h-[calc(100dvh-12.5rem)]"
						onpointermove={slide}
					>
						{#each library.letters as { letter, titleId } (letter)}
							<button
								type="button"
								class="max-h-8 min-h-0 w-8 flex-1 rounded text-xs leading-none text-muted-foreground hover:bg-muted hover:text-foreground"
								aria-label="Go to {letter}"
								onclick={() => jumpTo(titleId)}
							>
								{letter}
							</button>
						{/each}
					</nav>
				{/if}
			</div>
		{/if}
	</LoadState>
{/if}
