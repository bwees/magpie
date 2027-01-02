<script lang="ts">
	import Settings from '@lucide/svelte/icons/settings';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { Button } from '$lib/components/ui/button';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import AgentsTab from '$lib/transcode/AgentsTab.svelte';
	import { AgentsManager } from '$lib/transcode/agents-manager.svelte';

	const AGENTS_TITLE = 'Agents';

	const manager = new AgentsManager();
	const online = $derived(manager.agents.filter((agent) => agent.online).length);
	const offline = $derived(manager.agents.length - online);
	const counts = $derived(
		manager.agents.length > 0 ? `${online} online · ${offline} offline` : undefined
	);
</script>

<svelte:head>
	<title>{AGENTS_TITLE} · {NAV_ITEMS.ACTIVITY.label} · Magpie</title>
</svelte:head>

<PageHeader title={AGENTS_TITLE} meta={counts}>
	{#snippet actions()}
		<Button variant="outline" size="sm" href={settingsPath(SettingsSection.AGENTS)}>
			<Settings />
			Agent settings
		</Button>
	{/snippet}
</PageHeader>

<AgentsTab {manager} />
