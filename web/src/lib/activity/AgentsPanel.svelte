<script lang="ts">
	import LoadError from '$lib/components/LoadError.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { TONE_DOT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatSize } from '$lib/format';
	import { AGENTS_PATH } from '$lib/navigation/nav';
	import { agentStatus } from '$lib/transcode/agent-status';
	import { formatLinkSpeed } from '$lib/transcode/agents';
	import { LoadState } from '$lib/transcode/agents-manager.svelte';
	import type { ActivityBoard } from './activity-board.svelte';
	import SideSection from './SideSection.svelte';

	let { board }: { board: ActivityBoard } = $props();

	const agents = $derived(board.agents);
</script>

<SideSection title="Agents" more="Manage" href={AGENTS_PATH}>
	{#if agents.loadState === LoadState.LOADING}
		<Skeleton class="h-16 w-full rounded-xl" aria-label="Loading agents" />
	{:else if agents.loadState === LoadState.ERROR}
		<LoadError what="agents" detail={agents.error} onRetry={() => agents.load()} />
	{:else if agents.agents.length === 0}
		<p class="type-meta">No agents yet.</p>
	{:else}
		<ul class="divide-y rounded-xl border bg-card">
			{#each agents.agents as agent (agent.id)}
				{@const status = agentStatus(agent)}
				<li class="px-4 py-2.5">
					<div class="flex items-center gap-2">
						<span
							class={['size-2 shrink-0 rounded-full', TONE_DOT[status.tone]]}
							role="img"
							aria-label={status.label}
						></span>
						<span class="type-row truncate">{agent.hostname}</span>
						{#if agent.draining}
							<Badge variant="secondary">Draining</Badge>
						{/if}
						<span class="type-meta ml-auto shrink-0 tabular-nums">
							{agent.online
								? `${board.jobs.busySlots(agent.id)} / ${agent.usableSlots} slots`
								: 'Offline'}
						</span>
					</div>
					<p class="type-meta tabular-nums">
						{#if agent.online}
							{agent.devices.map((device) => device.name).join(', ') || 'No GPU'} ·
							{formatSize(agent.scratchFreeBytes)} free · {formatLinkSpeed(agent.throughputBps)}
						{:else}
							Last seen <RelativeTime at={agent.lastSeenAt} />
						{/if}
					</p>
				</li>
			{/each}
		</ul>
	{/if}
</SideSection>
