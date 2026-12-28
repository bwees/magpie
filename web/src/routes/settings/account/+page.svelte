<script lang="ts">
	import OwnTitlesRow from '$lib/notifications/OwnTitlesRow.svelte';
	import LocalPasswordCard from '$lib/session/LocalPasswordCard.svelte';
	import { getSession } from '$lib/session/session.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';

	const session = getSession();
</script>

<div class="grid gap-8">
	<SettingsGroup title="Your library">
		<OwnTitlesRow />
	</SettingsGroup>
	{#if session.user?.localAdmin}
		<LocalPasswordCard />
	{/if}
</div>
