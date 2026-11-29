<script lang="ts">
	import { NAV_ITEMS } from '$lib/navigation/nav';
	import StorageView from '$lib/storage/StorageView.svelte';
</script>

<svelte:head>
	<title>{NAV_ITEMS.STORAGE.label} · Magpie</title>
</svelte:head>

<StorageView />
