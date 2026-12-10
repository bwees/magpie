<script lang="ts">
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import RequestsScreen from '$lib/requests/RequestsScreen.svelte';
	import { getSession } from '$lib/session/session.svelte';

	const session = getSession();
</script>

<svelte:head>
	<title>Requests · Magpie</title>
</svelte:head>

<PageHeader title={NAV_ITEMS.REQUESTS.label} />

{#if session.user}
	<RequestsScreen viewer={{ id: session.user.id, admin: session.isAdmin }} />
{/if}
