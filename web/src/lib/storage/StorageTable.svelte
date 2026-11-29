<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Eye from '@lucide/svelte/icons/eye';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import * as Table from '$lib/components/ui/table';
	import { titlePath } from '$lib/catalog/images';
	import { cn } from '$lib/utils';
	import type { StorageThresholdsResponse } from '$lib/sdk';
	import { Selection, type StorageManager } from './storage-manager.svelte';
	import {
		REASON_LABELS,
		SECTION_LABELS,
		StorageSection,
		SuggestionReason,
		combinedReasons,
		combinedWatch,
		formatLastWatched,
		formatStorageSize,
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

	const COLUMN_COUNT = 7;

	const REASON_CLASSES: Record<SuggestionReason, string> = {
		[SuggestionReason.NEVER_WATCHED]: 'bg-destructive/15 text-destructive',
		[SuggestionReason.STALE]: 'bg-amber-500/15 text-amber-400',
		[SuggestionReason.FINISHED_SEASON]: 'bg-primary/15 text-primary',
		[SuggestionReason.LARGE]: 'bg-muted text-muted-foreground'
	};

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
			<span class={cn('rounded px-1.5 py-0.5 text-xs whitespace-nowrap', REASON_CLASSES[reason])}>
				{REASON_LABELS[reason]}
			</span>
		{/each}
	</div>
{/snippet}

{#snippet keepAction(
	section: StorageSection,
	units: StorageUnit[],
	wholeTitle: boolean,
	name: string
)}
	{@const busy = units.some((unit) => manager.keeping.has(unit.key))}
	{#if section === StorageSection.KEPT}
		<Button
			size="icon-sm"
			variant="ghost"
			title="Show in suggestions again"
			aria-label={`Show ${name} in suggestions again`}
			disabled={busy}
			onclick={() => manager.showAgain(units)}
		>
			<Eye />
		</Button>
	{:else if section !== StorageSection.OTHER}
		<Button
			size="icon-sm"
			variant="ghost"
			title="Keep: hide from suggestions"
			aria-label={`Keep ${name}`}
			disabled={busy}
			onclick={() => manager.keep(units, wholeTitle)}
		>
			<ShieldCheck />
		</Button>
	{/if}
{/snippet}

{#snippet sectionHeader(view: StorageSectionView)}
	{@const collapsed = manager.collapsed.has(view.section)}
	<Table.Row class="bg-muted/40 hover:bg-muted/40">
		<Table.Cell class="w-10">
			{@render check(view.units, `Select all in ${SECTION_LABELS[view.section]}`)}
		</Table.Cell>
		<Table.Cell colspan={COLUMN_COUNT - 1}>
			<button
				type="button"
				class="flex w-full items-center gap-2 text-left"
				aria-expanded={!collapsed}
				onclick={() => manager.toggleSection(view.section)}
			>
				{#if collapsed}<ChevronRight class="size-4" />{:else}<ChevronDown class="size-4" />{/if}
				<span class="font-medium">{SECTION_LABELS[view.section]}</span>
				<span class="hidden text-xs text-muted-foreground sm:inline"
					>{sectionHint(view.section, thresholds)}</span
				>
				<span class="ml-auto text-sm text-muted-foreground tabular-nums">
					{view.units.length} · {formatStorageSize(view.sizeBytes)}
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
		<Table.Cell class="max-w-72">
			<div class="flex items-center gap-1.5">
				{#if series}
					<button
						type="button"
						class="-ml-1 rounded p-0.5 hover:bg-muted"
						aria-expanded={expanded}
						aria-label={`${expanded ? 'Hide' : 'Show'} seasons of ${row.title.name}`}
						onclick={() => manager.toggleRow(row)}
					>
						{#if expanded}<ChevronDown class="size-4" />{:else}<ChevronRight class="size-4" />{/if}
					</button>
				{/if}
				<div class="min-w-0">
					<a class="block truncate font-medium hover:underline" href={titlePath(row.title.title)}
						>{row.title.name}</a
					>
					<div class="truncate text-xs text-muted-foreground">{rowSubtitle(row)}</div>
				</div>
			</div>
		</Table.Cell>
		<Table.Cell class="whitespace-nowrap tabular-nums"
			>{formatStorageSize(row.sizeBytes)}</Table.Cell
		>
		<Table.Cell class="whitespace-nowrap text-muted-foreground">
			{formatLastWatched(watch, now)}
		</Table.Cell>
		<Table.Cell class="hidden text-muted-foreground tabular-nums md:table-cell">
			{watch.plays}
		</Table.Cell>
		<Table.Cell class="hidden md:table-cell"
			>{@render reasons(combinedReasons(row.units))}</Table.Cell
		>
		<Table.Cell class="text-right">
			{@render keepAction(view.section, row.units, true, row.title.name)}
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
					>{formatStorageSize(unit.group.sizeBytes)}</Table.Cell
				>
				<Table.Cell class="whitespace-nowrap text-muted-foreground">
					{formatLastWatched(unit.group.watch, now)}
				</Table.Cell>
				<Table.Cell class="hidden text-muted-foreground tabular-nums md:table-cell">
					{unit.group.watch.plays}
				</Table.Cell>
				<Table.Cell class="hidden md:table-cell">
					{@render reasons(combinedReasons([unit]))}
				</Table.Cell>
				<Table.Cell class="text-right">
					{@render keepAction(view.section, [unit], false, name)}
				</Table.Cell>
			</Table.Row>
		{/each}
	{/if}
{/snippet}

<div class="overflow-x-auto rounded-xl border">
	<Table.Root>
		<Table.Header>
			<Table.Row>
				<Table.Head class="w-10"><span class="sr-only">Select</span></Table.Head>
				<Table.Head>Title</Table.Head>
				<Table.Head>Size</Table.Head>
				<Table.Head class="whitespace-nowrap">Last watched</Table.Head>
				<Table.Head class="hidden md:table-cell">Plays</Table.Head>
				<Table.Head class="hidden md:table-cell">Why</Table.Head>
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
