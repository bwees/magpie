<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Search from '@lucide/svelte/icons/search';
	import LoadError from '$lib/components/LoadError.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { StatusSize, StatusStage } from '$lib/components/status';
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
	import LibraryRow from './LibraryRow.svelte';
	import LibraryShortlist from './LibraryShortlist.svelte';

	const KINDS = Object.values(LibraryKind);
	const SORTS = Object.values(LibrarySort);
	const SEPARATOR = ' · ';
	const SKELETON_ROWS = 10;
	const ENTER = 'Enter';

	const shell = getShell();
	const library = shell.library;
	library.show(libraryQueryFrom(page.url.searchParams));

	const upcoming = $derived(library.upcoming());
	const shortlists = $derived(
		library.browsing && (library.incomplete.length > 0 || upcoming.length > 0)
	);
	const letters = $derived(
		library.sections.length > 1 ? library.sections.map((section) => section.letter) : []
	);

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

	function meta({ title, facts, sizeBytes }: LibraryEntry): string {
		const size = sizeBytes > 0 ? formatSize(sizeBytes) : '';
		return [title.year || '', facts, size].filter(Boolean).join(SEPARATOR);
	}

	function missingText({ status, missing, title }: LibraryEntry): string {
		if (title.seasonCount > 0) return `${missing} of ${title.wantedEpisodeCount} missing`;
		return status?.label ?? '';
	}

	function showKind(kind: LibraryKind): void {
		library.kind = kind;
		syncUrl();
	}

	function jumpTo(letter: string): void {
		document.getElementById(letterId(letter))?.scrollIntoView();
	}

	/** A finger slides over the letters, as on a phone's contact list. */
	function slide(event: PointerEvent & { currentTarget: HTMLElement }): void {
		if (event.buttons === 0) return;
		const { left, width } = event.currentTarget.getBoundingClientRect();
		const target = document.elementFromPoint(left + width / 2, event.clientY);
		if (target instanceof HTMLButtonElement) target.click();
	}

	const letterId = (letter: string) => `letter-${letter}`;
</script>

<PageHeader title={NAV_ITEMS.LIBRARY.label} class="mb-4" />

{#snippet status(entry: LibraryEntry)}
	{#if entry.status && entry.status.stage !== StatusStage.AVAILABLE}
		<StatusIcon
			stage={entry.status.stage}
			label={entry.status.label}
			name={entry.title.name}
			size={StatusSize.SMALL}
			class="relative z-10"
		/>
	{/if}
{/snippet}

{#if library.titles.empty}
	<AddFirstTitles />
{:else}
	<div
		class={[
			'mb-4 flex flex-wrap items-center gap-2',
			library.titles.status === LoadStatus.ERROR && 'hidden'
		]}
	>
		<div class="relative w-full sm:w-80">
			<Search
				class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
				aria-hidden="true"
			/>
			<Input
				type="search"
				class="pl-8"
				placeholder="Find in your library"
				aria-label="Find in your library"
				autocomplete="off"
				bind:value={library.find}
				oninput={syncUrl}
				onkeydown={(event) => {
					if (event.key === ENTER && library.best) void goto(titlePath(library.best.title.id));
				}}
			/>
		</div>
		<Tabs.Root bind:value={library.kind} onValueChange={syncUrl}>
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
		<Select.Root type="single" bind:value={library.sort} onValueChange={syncUrl}>
			<Select.Trigger class="ml-auto w-36 sm:w-40" aria-label="Sort">
				{SORT_LABELS[library.sort]}
			</Select.Trigger>
			<Select.Content>
				{#each SORTS as sort (sort)}
					<Select.Item value={sort} label={SORT_LABELS[sort]} />
				{/each}
			</Select.Content>
		</Select.Root>
	</div>

	<LoadState
		block={library.titles}
		what="your library"
		empty=""
		onRetry={() => library.load()}
		rows={SKELETON_ROWS}
	>
		{#if library.detailsError}
			<LoadError
				what="the status of your titles"
				detail={library.detailsError}
				onRetry={() => library.loadDetails()}
				class="mb-4"
			/>
		{/if}

		{#if shortlists}
			<div class="mb-6 grid grid-cols-1 gap-x-8 gap-y-4 border-b pb-6 lg:grid-cols-2">
				{#if library.incomplete.length > 0}
					<LibraryShortlist heading="Missing" items={library.incomplete}>
						{#snippet row(entry: LibraryEntry)}
							<LibraryRow title={entry.title} meta={missingText(entry)}>
								{@render status(entry)}
							</LibraryRow>
						{/snippet}
					</LibraryShortlist>
				{/if}
				{#if upcoming.length > 0}
					<LibraryShortlist heading="Coming up" items={upcoming}>
						{#snippet row(next: (typeof upcoming)[number])}
							<LibraryRow title={next.title} meta={next.what}>
								<RelativeTime at={next.at} class="type-meta shrink-0" />
							</LibraryRow>
						{/snippet}
					</LibraryShortlist>
				{/if}
			</div>
		{/if}

		{#if library.shown.length === 0}
			<p class="type-meta mb-3">
				{library.kind === LibraryKind.ALL
					? 'No title in your library matches.'
					: `No match in ${KIND_LABELS[library.kind]}.`}
			</p>
			{#if library.elsewhere > 0}
				<Button onclick={() => showKind(LibraryKind.ALL)}>
					Show {library.elsewhere} in {KIND_LABELS[LibraryKind.ALL]}
				</Button>
			{/if}
			<Button variant="outline" onclick={() => shell.search.type(library.find)}>Search TMDB</Button>
		{:else}
			<div class="flex gap-2">
				<div class="min-w-0 flex-1">
					{#each library.sections as { letter, entries } (letter)}
						<section
							id={letter && letterId(letter)}
							aria-label={letter || undefined}
							class="scroll-mt-14"
						>
							{#if letter}
								<h2 class="px-2 pt-3 pb-1 text-sm font-semibold text-muted-foreground">{letter}</h2>
							{/if}
							<ul class="grid grid-cols-1 gap-x-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
								{#each entries as entry (entry.title.id)}
									<LibraryRow title={entry.title} meta={meta(entry)}>
										{#if library.sort === LibrarySort.ADDED}
											<RelativeTime at={entry.title.addedAt} class="type-meta shrink-0" />
										{/if}
										{@render status(entry)}
									</LibraryRow>
								{/each}
							</ul>
						</section>
					{/each}
				</div>
				{#if letters.length > 0}
					<nav
						aria-label="Letters"
						class="sticky top-16 -mr-3 flex h-[calc(100dvh-9rem)] touch-none flex-col self-start md:h-[calc(100dvh-5rem)]"
						onpointermove={slide}
					>
						{#each letters as letter (letter)}
							<button
								type="button"
								class="max-h-8 min-h-0 w-8 flex-1 rounded text-xs leading-5 text-muted-foreground hover:bg-muted hover:text-foreground"
								aria-label="Go to {letter}"
								onclick={() => jumpTo(letter)}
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
