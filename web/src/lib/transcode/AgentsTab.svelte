<script lang="ts">
	import { onMount } from 'svelte';
	import Terminal from '@lucide/svelte/icons/terminal';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { getLive } from '$lib/live/live-client.svelte';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import AgentCard from './AgentCard.svelte';
	import { AgentsManager, LoadState } from './agents-manager.svelte';
	import { dockerRunCommand } from './docker-run';

	const SKELETON_CARDS = 2;

	let { manager = new AgentsManager() }: { manager?: AgentsManager } = $props();
	const live = getLive();

	onMount(() => {
		void manager.load();
		return manager.watch(live);
	});
</script>

{#if manager.loadState === LoadState.LOADING}
	<div class="grid gap-4 xl:grid-cols-2" aria-busy="true" aria-label="Loading agents">
		{#each { length: SKELETON_CARDS }, i (i)}
			<Skeleton class="h-64 rounded-xl" />
		{/each}
	</div>
{:else if manager.loadState === LoadState.ERROR}
	<LoadError what="agents" detail={manager.error} onRetry={() => manager.load()} />
{:else}
	{#if manager.agents.length === 0}
		<EmptyState>No agents have connected. An agent shows here once it connects.</EmptyState>
	{:else}
		<ul aria-label="Agents" class="grid items-start gap-4 xl:grid-cols-2">
			{#each manager.agents as agent (agent.id)}
				<AgentCard {agent} {manager} />
			{/each}
		</ul>
	{/if}

	<section
		aria-labelledby="agent-setup"
		class="mt-8 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-3 border-t pt-6"
	>
		<div
			class="grid size-9 place-items-center rounded-lg border bg-muted/50 text-muted-foreground"
			aria-hidden="true"
		>
			<Terminal class="size-4" />
		</div>
		<div class="min-w-0">
			<h2 id="agent-setup" class="type-section">Set up an agent</h2>
			<p class="type-meta mt-1">
				Start an agent on a machine with a GPU. Use the shared secret from
				<a
					class="text-primary underline-offset-4 hover:underline"
					href={settingsPath(SettingsSection.AGENTS)}>Agent settings</a
				>.
			</p>
		</div>
		<details class="col-start-2 min-w-0" open={manager.agents.length === 0}>
			<summary class="cursor-pointer text-sm text-primary">Show Docker command</summary>
			<pre
				class="mt-2 max-w-full overflow-x-auto rounded-md border bg-muted p-3 font-mono text-xs">{dockerRunCommand(
					location.origin
				)}</pre>
		</details>
	</section>
{/if}
