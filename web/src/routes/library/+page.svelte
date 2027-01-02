<script lang="ts">
	import LibraryView from '$lib/catalog/LibraryView.svelte';
	import { NAV_ITEMS } from '$lib/navigation/nav';
</script>

<svelte:head>
	<title>{NAV_ITEMS.LIBRARY.label} · Magpie</title>
</svelte:head>

<LibraryView />
