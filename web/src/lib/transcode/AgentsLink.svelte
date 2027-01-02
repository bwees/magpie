<script lang="ts">
	import { StatusTone, TONE_DOT } from '$lib/components/status';
	import { Button } from '$lib/components/ui/button';
	import { cn } from '$lib/utils';
	import { LoadState, type AgentsManager } from './agents-manager.svelte';

	let { manager, href }: { manager: AgentsManager; href: string } = $props();

	const online = $derived(manager.agents.filter((agent) => agent.online).length);
	const total = $derived(manager.agents.length);
	const tone = $derived(online === total ? StatusTone.DONE : StatusTone.WAITING);
</script>

<Button variant="outline" size="sm" {href}>
	{#if manager.loadState === LoadState.READY && total > 0}
		<span class={cn('size-2 rounded-full', TONE_DOT[tone])}></span>
		<span class="tabular-nums">{online} of {total} agents</span>
	{:else}
		Agents
	{/if}
</Button>
