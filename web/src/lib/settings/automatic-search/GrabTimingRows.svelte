<script lang="ts">
	import { onMount } from 'svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { GrabTimingManager, LIMITS } from './grab-timing.svelte';

	const manager = new GrabTimingManager();
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});
</script>

{#if manager.status === LoadStatus.ERROR}
	<LoadError what="the wait times" detail={manager.error} onRetry={() => manager.load()} />
{:else}
	{@const locked = manager.saving || manager.status === LoadStatus.LOADING}
	<SettingRow
		id="delay"
		inline
		label="Wait for a better release"
		help="Not for a release at the cutoff or at the top score."
	>
		<NumberField
			id="delay"
			unit="min"
			min={LIMITS.DELAY_MINUTES.MIN}
			max={LIMITS.DELAY_MINUTES.MAX}
			disabled={locked}
			bind:value={manager.draft.defaultDelayMinutes}
		/>
	</SettingRow>
	<SettingRow id="settle" inline label="Wait for slow indexers">
		<NumberField
			id="settle"
			unit="sec"
			min={LIMITS.SETTLE_SECONDS.MIN}
			max={LIMITS.SETTLE_SECONDS.MAX}
			disabled={locked}
			bind:value={manager.draft.settleWindowSeconds}
		/>
		{#snippet below()}
			{#if manager.draftError}
				<p class="text-sm text-destructive" role="alert">{manager.draftError}</p>
			{/if}
		{/snippet}
	</SettingRow>
{/if}
