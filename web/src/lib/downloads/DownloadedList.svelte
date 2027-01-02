<script lang="ts">
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import { Button } from '$lib/components/ui/button';
	import { formatSize } from '$lib/format';
	import type { DownloadsManager } from './downloads-manager.svelte';
	import { STATE_LABELS, formatRatio } from './downloads';

	/** The finished downloads: they seed, or they wait for an import. */
	let { manager }: { manager: DownloadsManager } = $props();
</script>

{#if manager.finished.length === 0}
	<EmptyState>No finished downloads.</EmptyState>
{:else}
	<ul class="divide-y rounded-xl border">
		{#each manager.finished as download (download.id)}
			<li class="flex items-center gap-3 px-3 py-2.5">
				<div class="min-w-0 flex-1">
					<p class="type-row truncate">{download.titleName}</p>
					<p class="type-meta truncate" title={download.releaseName}>{download.releaseName}</p>
					<p class="type-meta tabular-nums">
						{STATE_LABELS[download.state] ?? download.state} · Ratio {formatRatio(download.ratio)} ·
						{formatSize(download.sizeBytes)}
					</p>
				</div>
				<Button
					size="icon-sm"
					variant="ghost"
					title="Remove"
					aria-label={`Remove ${download.releaseName}`}
					disabled={manager.removing.has(download.id)}
					onclick={() => manager.askRemove(download)}
				>
					<Trash2 />
				</Button>
			</li>
		{/each}
	</ul>
{/if}
