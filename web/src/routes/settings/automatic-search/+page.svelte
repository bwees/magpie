<script lang="ts">
	import GrabTimingRows from '$lib/settings/automatic-search/GrabTimingRows.svelte';
	import ScheduleRows from '$lib/settings/automatic-search/ScheduleRows.svelte';
	import SearchOnAddRow from '$lib/settings/automatic-search/SearchOnAddRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
</script>

<div class="grid gap-8">
	<SettingsGroup title="When to search">
		<SearchOnAddRow />
		<ScheduleRows />
	</SettingsGroup>
	<SettingsGroup title="Before a grab">
		<GrabTimingRows />
	</SettingsGroup>
</div>
