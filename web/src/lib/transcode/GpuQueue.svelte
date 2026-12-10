<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import X from '@lucide/svelte/icons/x';
	import { Button } from '$lib/components/ui/button';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import type { GpuJobsManager } from './gpu-jobs-manager.svelte';
	import { attemptLabel, jobName, kindLabel, originLabel } from './gpu-jobs';

	let { manager }: { manager: GpuJobsManager } = $props();
</script>

{#if manager.queuedOnPage.length === 0}
	<EmptyState>Nothing is waiting.</EmptyState>
{:else}
	<ul class="divide-y rounded-xl border">
		{#each manager.queuedOnPage as job (job.id)}
			<li class="flex items-center gap-3 px-3 py-2.5">
				<div class="min-w-0 flex-1">
					<p class="truncate text-sm font-medium">{jobName(job)}</p>
					<p class="truncate text-xs text-muted-foreground">
						{kindLabel(job)} · {originLabel(job.origin)}
						{#if job.attempt > 1}
							· {attemptLabel(job)}
						{/if}
					</p>
				</div>
				<Button
					size="icon-sm"
					variant="ghost"
					title="Cancel"
					aria-label={`Cancel ${jobName(job)}`}
					disabled={manager.busy.has(job.id)}
					onclick={() => manager.cancel(job)}
				>
					<X />
				</Button>
			</li>
		{/each}
	</ul>
	{#if manager.queuedPages > 1}
		<div class="flex items-center justify-end gap-2">
			<span class="text-xs text-muted-foreground tabular-nums">
				Page {manager.queuedPage + 1} of {manager.queuedPages}
			</span>
			<Button
				size="icon-sm"
				variant="outline"
				title="Previous page"
				aria-label="Previous page"
				disabled={manager.queuedPage === 0}
				onclick={() => manager.previousQueuedPage()}
			>
				<ChevronLeft />
			</Button>
			<Button
				size="icon-sm"
				variant="outline"
				title="Next page"
				aria-label="Next page"
				disabled={manager.queuedPage === manager.queuedPages - 1}
				onclick={() => manager.nextQueuedPage()}
			>
				<ChevronRight />
			</Button>
		</div>
	{/if}
{/if}
