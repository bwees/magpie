<script lang="ts">
	import { onMount } from 'svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { LIMITS } from './schedules';
	import { SchedulesManager } from './schedules-manager.svelte';

	const manager = new SchedulesManager();
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});
</script>

{#if manager.status === LoadStatus.ERROR}
	<LoadError what="the schedules" detail={manager.error} onRetry={() => manager.load()} />
{:else}
	{@const locked = manager.saving || manager.status === LoadStatus.LOADING}
	<SettingRow
		id="rss-interval"
		inline
		label="Check for new releases every"
		help="Per indexer, over RSS."
	>
		<NumberField
			id="rss-interval"
			unit="min"
			min={LIMITS.RSS_MINUTES.MIN}
			max={LIMITS.RSS_MINUTES.MAX}
			disabled={locked}
			bind:value={manager.draft.rssIntervalMinutes}
		/>
	</SettingRow>
	<SettingRow id="missing-sweep" inline label="Search for missing titles every">
		<NumberField
			id="missing-sweep"
			unit="days"
			min={LIMITS.MISSING_SWEEP_DAYS.MIN}
			max={LIMITS.MISSING_SWEEP_DAYS.MAX}
			disabled={locked}
			bind:value={manager.draft.missingSweepDays}
		/>
	</SettingRow>
	<SettingRow
		id="cutoff-sweep"
		inline
		label="Search for upgrades every"
		help="Only titles below their quality cutoff."
	>
		<NumberField
			id="cutoff-sweep"
			unit="days"
			min={LIMITS.CUTOFF_SWEEP_DAYS.MIN}
			max={LIMITS.CUTOFF_SWEEP_DAYS.MAX}
			disabled={locked}
			bind:value={manager.draft.cutoffSweepDays}
		/>
		{#snippet below()}
			{#if manager.draftError}
				<p class="text-sm text-destructive" role="alert">{manager.draftError}</p>
			{/if}
		{/snippet}
	</SettingRow>
{/if}
