<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import Undo2 from '@lucide/svelte/icons/undo-2';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import * as Table from '$lib/components/ui/table';
	import { titlePath } from '$lib/catalog/images';
	import { formatSize } from '$lib/format';
	import { cn } from '$lib/utils';
	import type { StorageThresholdsResponse } from '$lib/sdk';
	import { Selection, type StorageManager } from './storage-manager.svelte';
	import {
		REASON_LABELS,
		SECTION_LABELS,
		StorageSection,
		SuggestionReason,
		alsoReasons,
		combinedWatch,
		formatLastWatched,
		isSeries,
		sectionHint,
		seasonLabel,
		seasonsSummary,
		type StorageRow,
		type StorageSectionView,
		type StorageUnit
	} from './storage';

	let {
		manager,
		thresholds,
		now
	}: { manager: StorageManager; thresholds: StorageThresholdsResponse; now: number } = $props();

	const BASE_COLUMNS = 6;

	const showAlso = $derived(
		manager.sections.some((view) =>
			view.rows.some((row) => alsoReasons(view.section, row.units).length > 0)
		)
	);
	const columnCount = $derived(showAlso ? BASE_COLUMNS + 1 : BASE_COLUMNS);

	function rowSubtitle(row: StorageRow): string {
		if (!isSeries(row.title)) return row.title.year ? `Movie · ${row.title.year}` : 'Movie';
		const all = row.title.seasons.length;
		if (row.units.length === all) return `Series · ${all} ${all === 1 ? 'season' : 'seasons'}`;
		return `Series · ${seasonsSummary(row.units)} of ${all}`;
	}

	function episodesLabel(unit: StorageUnit): string {
		return `${unit.group.episodesWatched}/${unit.group.episodes} watched`;
	}
</script>

{#snippet check(units: StorageUnit[], label: string)}
	{@const selection = manager.selectionOf(units)}
	<Checkbox
		aria-label={label}
		checked={selection === Selection.ALL}
		indeterminate={selection === Selection.SOME}
		onCheckedChange={() => manager.toggleSelection(units)}
	/>
{/snippet}

{#snippet reasons(list: SuggestionReason[])}
	<div class="flex flex-wrap gap-1">
		{#each list as reason (reason)}
			<span
				class={cn('rounded px-1.5 py-0.5 text-xs whitespace-nowrap', TONE_SOFT[StatusTone.INFO])}
			>
				{REASON_LABELS[reason]}
			</span>
		{/each}
	</div>
{/snippet}

{#snippet keepAction(section: StorageSection, units: StorageUnit[], name: string)}
	{@const busy = units.some((unit) => manager.keeping.has(unit.key))}
	{#if section === StorageSection.KEPT}
		<Button
			size="sm"
			variant="ghost"
			aria-label={`Show ${name} in suggestions again`}
			disabled={busy}
			onclick={() => manager.showAgain(units)}
		>
			<Undo2 />Show again
		</Button>
	{:else if section !== StorageSection.OTHER}
		<Button
			size="sm"
			variant="ghost"
			aria-label={`Keep ${name}: hide it from suggestions`}
			disabled={busy}
			onclick={() => manager.keep(units)}
		>
			<ShieldCheck />Keep
		</Button>
	{/if}
{/snippet}

{#snippet sectionHeader(view: StorageSectionView)}
	{@const collapsed = manager.collapsed.has(view.section)}
	<Table.Row class="bg-muted/40 hover:bg-muted/40">
		<Table.Cell class="w-10">
			{@render check(view.units, `Select all in ${SECTION_LABELS[view.section]}`)}
		</Table.Cell>
		<Table.Cell colspan={columnCount - 1}>
			<button
				type="button"
				class="flex w-full items-center gap-2 text-left"
				aria-expanded={!collapsed}
				onclick={() => manager.toggleSection(view.section)}
			>
				{#if collapsed}<ChevronRight class="size-4" />{:else}<ChevronDown class="size-4" />{/if}
				<span class="font-medium">{SECTION_LABELS[view.section]}</span>
				<span class="hidden text-xs text-muted-foreground @2xl:inline"
					>{sectionHint(view.section, thresholds)}</span
				>
				<span class="ml-auto text-sm text-muted-foreground tabular-nums">
					{view.units.length} · {formatSize(view.sizeBytes)}
				</span>
			</button>
		</Table.Cell>
	</Table.Row>
{/snippet}

{#snippet titleRow(view: StorageSectionView, row: StorageRow)}
	{@const series = isSeries(row.title)}
	{@const expanded = manager.expanded.has(row.key)}
	{@const watch = combinedWatch(row.units)}
	<Table.Row>
		<Table.Cell>{@render check(row.units, `Select ${row.title.name}`)}</Table.Cell>
		<Table.Cell class="w-full max-w-0">
			<div class="flex items-center gap-1.5">
				{#if series}
					<button
						type="button"
						class="-ml-1 rounded p-0.5 hover:bg-muted"
						aria-expanded={expanded}
						aria-label={`${expanded ? 'Hide' : 'Show'} seasons of ${row.title.name}`}
						title={`${expanded ? 'Hide' : 'Show'} seasons`}
						onclick={() => manager.toggleRow(row)}
					>
						{#if expanded}<ChevronDown class="size-4" />{:else}<ChevronRight class="size-4" />{/if}
					</button>
				{/if}
				<div class="min-w-0">
					<a class="block truncate font-medium hover:underline" href={titlePath(row.title.title)}
						>{row.title.name}</a
					>
					<div class="truncate text-xs text-muted-foreground">
						{rowSubtitle(row)}<span class="@2xl:hidden"
							>{` · ${formatLastWatched(watch, now)}`}</span
						>
					</div>
				</div>
			</div>
		</Table.Cell>
		<Table.Cell class="whitespace-nowrap tabular-nums">{formatSize(row.sizeBytes)}</Table.Cell>
		<Table.Cell class="hidden whitespace-nowrap text-muted-foreground @2xl:table-cell">
			{formatLastWatched(watch, now)}
		</Table.Cell>
		<Table.Cell class="hidden text-muted-foreground tabular-nums @2xl:table-cell">
			{watch.plays}
		</Table.Cell>
		{#if showAlso}
			<Table.Cell class="hidden @2xl:table-cell">
				{@render reasons(alsoReasons(view.section, row.units))}
			</Table.Cell>
		{/if}
		<Table.Cell class="text-right">
			{@render keepAction(view.section, row.units, row.title.name)}
		</Table.Cell>
	</Table.Row>
	{#if series && expanded}
		{#each row.units as unit (unit.key)}
			{@const name = `${row.title.name} ${seasonLabel(unit.group.season)}`}
			<Table.Row class="text-sm">
				<Table.Cell>{@render check([unit], `Select ${name}`)}</Table.Cell>
				<Table.Cell class="pl-9">
					{seasonLabel(unit.group.season)}
					<span class="ml-1 text-xs text-muted-foreground">{episodesLabel(unit)}</span>
				</Table.Cell>
				<Table.Cell class="whitespace-nowrap tabular-nums"
					>{formatSize(unit.group.sizeBytes)}</Table.Cell
				>
				<Table.Cell class="hidden whitespace-nowrap text-muted-foreground @2xl:table-cell">
					{formatLastWatched(unit.group.watch, now)}
				</Table.Cell>
				<Table.Cell class="hidden text-muted-foreground tabular-nums @2xl:table-cell">
					{unit.group.watch.plays}
				</Table.Cell>
				{#if showAlso}
					<Table.Cell class="hidden @2xl:table-cell">
						{@render reasons(alsoReasons(view.section, [unit]))}
					</Table.Cell>
				{/if}
				<Table.Cell class="text-right">
					{@render keepAction(view.section, [unit], name)}
				</Table.Cell>
			</Table.Row>
		{/each}
	{/if}
{/snippet}

<div class="@container overflow-x-auto rounded-xl border">
	<Table.Root>
		<Table.Header>
			<Table.Row>
				<Table.Head class="w-10"><span class="sr-only">Select</span></Table.Head>
				<Table.Head>Title</Table.Head>
				<Table.Head>Size</Table.Head>
				<Table.Head class="hidden whitespace-nowrap @2xl:table-cell">Last watched</Table.Head>
				<Table.Head class="hidden @2xl:table-cell">Plays</Table.Head>
				{#if showAlso}<Table.Head class="hidden @2xl:table-cell">Also</Table.Head>{/if}
				<Table.Head><span class="sr-only">Actions</span></Table.Head>
			</Table.Row>
		</Table.Header>
		<Table.Body>
			{#each manager.sections as view (view.section)}
				{@render sectionHeader(view)}
				{#if !manager.collapsed.has(view.section)}
					{#each view.rows as row (row.key)}
						{@render titleRow(view, row)}
					{/each}
				{/if}
			{/each}
		</Table.Body>
	</Table.Root>
</div>
