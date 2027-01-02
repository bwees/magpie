<script lang="ts">
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import {
		formatResponseTime,
		IndexerField,
		IndexerStatus,
		LIMITS,
		PRIVACY_LABELS,
		SEEDING_OVERRIDE_LABELS,
		SeedingOverride,
		seedingGoalsApply,
		type IndexerPrivacy
	} from './indexer-settings';
	import type { IndexerRow, IndexersManager } from './indexers-manager.svelte';

	let { row, manager }: { row: IndexerRow; manager: IndexersManager } = $props();

	const LABEL = 'mb-1 text-xs text-muted-foreground';

	const failing = $derived(row.indexer.status === IndexerStatus.FAILING);
	const goalsApply = $derived(seedingGoalsApply(row.draft.seedingOverride));
	const save = () => manager.saveRow(row);

	function setOverride(value: string) {
		row.draft.seedingOverride = value as SeedingOverride;
		save();
	}
</script>

<li
	class="grid grid-cols-2 gap-x-4 gap-y-3 px-4 py-3 text-sm @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto_auto]"
>
	<div>
		<div class="flex items-center gap-2">
			<span class="font-medium">{row.indexer.name}</span>
			{#if row.saving}
				<LoaderCircle class="size-3.5 animate-spin text-muted-foreground" aria-label="Saving" />
			{/if}
		</div>
		<div class="text-xs text-muted-foreground">
			{PRIVACY_LABELS[row.indexer.privacy as IndexerPrivacy] ?? row.indexer.privacy}
		</div>
		{#if row.error}
			<div class="mt-1 text-xs text-destructive" role="alert">{row.error}</div>
		{/if}
	</div>
	<div class="min-w-0">
		{#if failing}
			<Badge variant="destructive">Failing</Badge>
			<div class="mt-1 text-xs break-words text-muted-foreground">
				{row.indexer.lastError}
			</div>
		{:else}
			<Badge variant="secondary">OK</Badge>
		{/if}
	</div>
	<div class="tabular-nums">
		<p class={LABEL}>{IndexerField.RESPONSE}</p>
		{failing ? '—' : formatResponseTime(row.indexer.averageResponseMs)}
	</div>
	<div>
		<p class={LABEL}>{IndexerField.LAST_OK}</p>
		{#if row.indexer.lastOkAt}<RelativeTime at={row.indexer.lastOkAt} />{:else}—{/if}
	</div>
	<div>
		<p class={LABEL}>{IndexerField.PRIORITY}</p>
		<Input
			type="number"
			class="h-8 w-16"
			aria-label="Priority for {row.indexer.name}"
			min={LIMITS.PRIORITY.MIN}
			max={LIMITS.PRIORITY.MAX}
			bind:value={row.draft.priority}
			onchange={save}
		/>
	</div>
	<div>
		<p class={LABEL}>{IndexerField.MIN_SEEDERS}</p>
		<Input
			type="number"
			class="h-8 w-16"
			aria-label="Minimum seeders for {row.indexer.name}"
			min={LIMITS.MIN_SEEDERS.MIN}
			max={LIMITS.MIN_SEEDERS.MAX}
			bind:value={row.draft.minSeeders}
			onchange={save}
		/>
	</div>
	<div>
		<p class={LABEL}>{IndexerField.AFTER_DOWNLOAD}</p>
		<Select.Root type="single" value={row.draft.seedingOverride} onValueChange={setOverride}>
			<Select.Trigger size="sm" class="w-36" aria-label="After download for {row.indexer.name}">
				{SEEDING_OVERRIDE_LABELS[row.draft.seedingOverride]}
			</Select.Trigger>
			<Select.Content>
				{#each Object.values(SeedingOverride) as override (override)}
					<Select.Item value={override} label={SEEDING_OVERRIDE_LABELS[override]} />
				{/each}
			</Select.Content>
		</Select.Root>
	</div>
	<div class="@max-2xl:col-span-2">
		<p class={LABEL}>{IndexerField.SEEDING_GOAL}</p>
		<div class="flex items-center gap-2">
			<Input
				type="number"
				class="h-8 w-24"
				placeholder="Global"
				aria-label="Seed ratio goal for {row.indexer.name}"
				min={LIMITS.SEED_RATIO.MIN}
				max={LIMITS.SEED_RATIO.MAX}
				step={LIMITS.SEED_RATIO.STEP}
				disabled={!goalsApply}
				bind:value={row.draft.seedRatio}
				onchange={save}
			/>
			<span class="text-xs text-muted-foreground">ratio</span>
			<Input
				type="number"
				class="h-8 w-24"
				placeholder="Global"
				aria-label="Seed days goal for {row.indexer.name}"
				min={LIMITS.SEED_DAYS.MIN}
				max={LIMITS.SEED_DAYS.MAX}
				disabled={!goalsApply}
				bind:value={row.draft.seedDays}
				onchange={save}
			/>
			<span class="text-xs text-muted-foreground">days</span>
		</div>
	</div>
</li>
