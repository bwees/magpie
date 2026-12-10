<script lang="ts">
	import AdminHome from '$lib/home/AdminHome.svelte';
	import RequesterHome from '$lib/home/RequesterHome.svelte';
	import PageHeader from '$lib/components/PageHeader.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';

	const session = getSession();
</script>

<svelte:head>
	<title>{NAV_ITEMS.HOME.label} · Magpie</title>
</svelte:head>

<PageHeader title={NAV_ITEMS.HOME.label} />

{#if session.isAdmin}
	<AdminHome />
{:else if session.user}
	<RequesterHome userId={session.user.id} />
{/if}
