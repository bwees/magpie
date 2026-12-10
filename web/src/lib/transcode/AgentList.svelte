<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { Badge } from '$lib/components/ui/badge';
	import LoadError from '$lib/components/LoadError.svelte';
	import { TONE_DOT } from '$lib/components/status';
	import { agentStatus } from './agent-status';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import type { ActivityBoard } from '$lib/activity/activity-board.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { formatSize } from '$lib/format';
	import { AGENTS_PATH } from '$lib/activity/problems-inbox.svelte';
	import { cn } from '$lib/utils';
	import { LoadState } from './agents-manager.svelte';
	import { formatLinkSpeed } from './agents';

	let { board }: { board: ActivityBoard } = $props();

	const SKELETON_ROWS = 2;
	const agents = $derived(board.agents);
</script>

<section aria-labelledby="agents">
	<div class="mb-3 flex items-baseline justify-between gap-2">
		<h2 id="agents" class="text-sm font-semibold">Agents</h2>
		<a href={AGENTS_PATH} class="text-xs text-muted-foreground hover:underline">Manage</a>
	</div>

	{#if agents.loadState === LoadState.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading agents">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-12 w-full rounded-lg" />
			{/each}
		</div>
	{:else if agents.loadState === LoadState.ERROR}
		<LoadError what="agents" detail={agents.error} onRetry={() => agents.load()} />
	{:else if agents.agents.length === 0}
		<a href={AGENTS_PATH} class="type-meta flex items-center gap-1 hover:text-foreground">
			No agents yet. Set one up
			<ChevronRight class="size-4" />
		</a>
	{:else}
		<ul class="divide-y rounded-xl border">
			{#each agents.agents as agent (agent.id)}
				{@const status = agentStatus(agent)}
				<li>
					<a
						href={AGENTS_PATH}
						class={cn(
							'flex flex-col gap-0.5 px-3 py-2.5 text-sm transition-colors hover:bg-muted/50',
							!agent.online && 'text-muted-foreground'
						)}
					>
						<span class="flex items-center gap-2">
							<span
								class={cn('size-2 shrink-0 rounded-full', TONE_DOT[status.tone])}
								aria-label={status.label}
								role="img"
							></span>
							<span class="truncate font-medium">{agent.hostname}</span>
							{#if agent.draining}
								<Badge variant="secondary">Draining</Badge>
							{/if}
							<span class="ml-auto shrink-0 text-xs text-muted-foreground tabular-nums">
								{#if agent.online}
									{board.busySlots(agent)} / {board.usableSlots(agent)} slots
								{:else}
									Offline
								{/if}
							</span>
						</span>
						<span class="truncate text-xs text-muted-foreground">
							{#if agent.online}
								{agent.devices.map((device) => device.name).join(', ') || 'No GPU'} ·
								{formatSize(agent.scratchFreeBytes)} free · {formatLinkSpeed(agent.throughputBps)}
							{:else}
								Last seen <RelativeTime at={agent.lastSeenAt} />
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</section>
