<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import { LoadStatus } from '$lib/load-status';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { SearchOptionsManager } from './search-options-manager.svelte';

	const manager = new SearchOptionsManager();

	onMount(() => {
		void manager.load();
	});
</script>

<SettingRow
	id="search-on-add"
	label="Search when a title is added"
	help="Search at once for requested and added titles. Titles from a scan or an import wait for the next search for missing titles."
	inline
>
	{#if manager.status === LoadStatus.LOADING}
		<Skeleton class="h-5 w-9 rounded-full" />
	{:else if manager.saved}
		<Switch
			id="search-on-add"
			checked={manager.saved.searchOnAdd}
			disabled={manager.saving}
			onCheckedChange={(checked) => manager.setSearchOnAdd(checked)}
		/>
	{/if}
	{#snippet below()}
		{#if manager.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-3">
				<p class="text-sm text-destructive" role="alert">{manager.error}</p>
				<Button size="sm" variant="outline" onclick={() => manager.load()}>Retry</Button>
			</div>
		{/if}
	{/snippet}
</SettingRow>
