<script lang="ts">
	import { onMount } from 'svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import { StorageThresholdsManager, THRESHOLD_FIELDS } from './storage-thresholds.svelte';

	const manager = new StorageThresholdsManager();
	trackUnsaved(manager);

	onMount(() => {
		void manager.load();
	});
</script>

<SettingsGroup
	id="storage-suggestions"
	title="Storage suggestions"
	description="When the Storage page suggests deleting a movie or season. A zero turns a rule off."
>
	{#if manager.status === LoadStatus.LOADING}
		<Skeleton class="h-32 w-full" />
	{:else if manager.status === LoadStatus.ERROR}
		<LoadError what="the storage rules" detail={manager.error} onRetry={() => manager.load()} />
	{:else}
		{#each THRESHOLD_FIELDS as { field, label, unit } (field)}
			<SettingRow id="storage-{field}" {label} inline>
				<NumberField id="storage-{field}" {unit} min={0} bind:value={manager.draft[field]} />
			</SettingRow>
		{/each}
		{#if manager.draftError}
			<p class="px-4 py-3 text-sm text-destructive sm:px-5" role="alert">{manager.draftError}</p>
		{/if}
	{/if}
</SettingsGroup>
