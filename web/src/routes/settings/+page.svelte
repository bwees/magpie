<script lang="ts">
	import { MediaQuery } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';

	/** Tailwind's lg: the sidebar shows next to the section, so the list is never a page of its own. */
	const sidebarShows = new MediaQuery('min-width: 64rem');

	$effect(() => {
		if (sidebarShows.current) {
			void goto(settingsPath(SettingsSection.ACCOUNT), { replaceState: true });
		}
	});
</script>
