<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import ConnectionFields from './ConnectionFields.svelte';
	import ConnectionResult from './ConnectionResult.svelte';
	import type { ConnectionsState } from './connections-state.svelte';
	import HealthBadge from './HealthBadge.svelte';
	import type { Service } from './services';

	let { connections, service }: { connections: ConnectionsState; service: Service } = $props();

	const form = $derived(connections.forms[service]);
	const health = $derived(connections.health[service]);
	const failed = $derived(form.lastTest !== undefined && !form.lastTest.passed);
	const titleId = $derived(`${form.spec.path}-title`);
</script>

<section
	id={form.spec.path}
	class="grid scroll-mt-20 gap-4 px-4 py-5 sm:px-5"
	aria-labelledby={titleId}
>
	<div class="flex items-start justify-between gap-4">
		<div class="grid min-w-0 gap-0.5">
			<div class="flex flex-wrap items-center gap-2">
				<h2 id={titleId} class="type-section">{form.spec.label}</h2>
				<HealthBadge {health} />
			</div>
			<p class="type-meta">{form.spec.description}</p>
		</div>
		<Button
			variant="outline"
			class="shrink-0"
			disabled={form.busy}
			onclick={() => connections.test(service)}
		>
			{form.testing ? 'Testing…' : failed ? 'Test again' : 'Test'}
		</Button>
	</div>
	<ConnectionFields {form} disabled={form.busy} />
	<ConnectionResult test={form.lastTest} label={form.spec.label} />
</section>
