<script lang="ts">
	import NotificationSettings from '$lib/notifications/NotificationSettings.svelte';
	import OwnTitlesRow from '$lib/notifications/OwnTitlesRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import { getSession } from '$lib/session/session.svelte';

	const session = getSession();
</script>

<div class="grid gap-8">
	<SettingsGroup title="Your library">
		<OwnTitlesRow />
	</SettingsGroup>
	<NotificationSettings admin={session.isAdmin} />
</div>
