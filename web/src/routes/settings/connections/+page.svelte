<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import ConnectionCard from '$lib/connections/ConnectionCard.svelte';
	import { ConnectionsState } from '$lib/connections/connections-state.svelte';
	import { SERVICE_ORDER } from '$lib/connections/services';
	import { getLive } from '$lib/live/live-client.svelte';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';

	const connections = new ConnectionsState(getLive());
	trackUnsaved(connections);

	onMount(() => {
		connections.load();
	});
	onDestroy(() => connections.destroy());
</script>

<LoadState
	block={{ status: connections.status, error: connections.error, empty: false }}
	what="connections"
	empty=""
	onRetry={() => connections.load()}
>
	<div class="divide-y overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
		{#each SERVICE_ORDER as service (service)}
			<ConnectionCard {connections} {service} />
		{/each}
	</div>
</LoadState>
