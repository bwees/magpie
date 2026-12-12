<script lang="ts">
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { LoadStatus } from '$lib/load-status';
	import type { BlocklistManager } from './blocklist-manager.svelte';
	import { REASON_LABELS } from './downloads';

	let { manager }: { manager: BlocklistManager } = $props();

	const SKELETON_ROWS = 3;
</script>

{#if manager.status === LoadStatus.LOADING}
	<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading the blocklist">
		{#each { length: SKELETON_ROWS }, i (i)}
			<Skeleton class="h-12 w-full rounded-lg" />
		{/each}
	</div>
{:else if manager.status === LoadStatus.ERROR}
	<div class="flex flex-wrap items-center gap-3 text-sm" role="alert">
		<span class="text-destructive">{manager.error}</span>
		<Button variant="outline" size="sm" onclick={() => manager.load()}>Retry</Button>
	</div>
{:else if manager.entries.length === 0}
	<p class="flex flex-col items-center gap-3 py-8 text-center text-sm text-muted-foreground">
		<ShieldCheck class="size-8" />
		No releases are blocklisted.
	</p>
{:else}
	<ul class="divide-y">
		{#each manager.entries as entry (entry.id)}
			<li class="flex flex-col gap-1.5 py-3">
				<p class="font-mono text-xs break-all">{entry.releaseName}</p>
				<div class="flex items-center justify-between gap-3">
					<div class="flex min-w-0 flex-col gap-1">
						<span class="truncate text-sm">{entry.titleName}</span>
						<span class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
							<Badge variant="destructive">{REASON_LABELS[entry.reason] ?? entry.reason}</Badge>
							<RelativeTime at={entry.at} />
							{#if entry.expiresAt}
								<span>
									·
									{#if manager.isExpired(entry)}
										expired
									{:else}
										expires <RelativeTime at={entry.expiresAt} />
									{/if}
								</span>
							{/if}
						</span>
					</div>
					<Button
						size="sm"
						variant="outline"
						disabled={manager.removing.has(entry.id)}
						onclick={() => manager.remove(entry)}
					>
						Remove
					</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}
