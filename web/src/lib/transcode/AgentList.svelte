<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import type { ActivityBoard } from '$lib/activity/activity-board.svelte';
	import { formatWhen } from '$lib/activity/format';
	import { AGENTS_PATH } from '$lib/home/needs-you.svelte';
	import { cn } from '$lib/utils';
	import { LoadState } from './agents-manager.svelte';
	import { formatBytes, formatLinkSpeed } from './agents';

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
		<div class="flex flex-wrap items-center gap-3 text-sm" role="alert">
			<span class="text-destructive">{agents.error}</span>
			<Button variant="outline" size="sm" onclick={() => agents.load()}>Retry</Button>
		</div>
	{:else if agents.agents.length === 0}
		<a
			href={AGENTS_PATH}
			class="flex items-center justify-between gap-2 rounded-xl border border-dashed p-4 text-sm text-muted-foreground hover:bg-muted/50"
		>
			No agents yet. Set one up
			<ChevronRight class="size-4" />
		</a>
	{:else}
		<ul class="divide-y rounded-xl border">
			{#each agents.agents as agent (agent.id)}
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
								class={cn(
									'size-2 shrink-0 rounded-full',
									agent.online ? 'bg-emerald-500' : 'bg-muted-foreground/50'
								)}
								aria-label={agent.online ? 'Online' : 'Offline'}
								role="img"
							></span>
							<span class="truncate font-medium">{agent.hostname}</span>
							{#if agent.draining}
								<Badge variant="secondary">Draining</Badge>
							{/if}
							<span class="ml-auto shrink-0 text-xs text-muted-foreground tabular-nums">
								{#if agent.online}
									{board.busySlots(agent)} / {board.totalSlots(agent)} slots
								{:else}
									Offline
								{/if}
							</span>
						</span>
						<span class="truncate text-xs text-muted-foreground">
							{#if agent.online}
								{agent.devices.map((device) => device.name).join(', ') || 'No GPU'} ·
								{formatBytes(agent.scratchFreeBytes)} free · {formatLinkSpeed(agent.throughputBps)}
							{:else}
								Last seen {formatWhen(agent.lastSeenAt)}
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</section>
