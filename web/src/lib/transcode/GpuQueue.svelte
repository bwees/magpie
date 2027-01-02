<script lang="ts">
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import X from '@lucide/svelte/icons/x';
	import { Button } from '$lib/components/ui/button';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import { SKIP_LABELS } from './transcode-settings';
	import type { GpuJobsManager } from './gpu-jobs-manager.svelte';
	import { attemptLabel, jobName, kindLabel, originLabel } from './gpu-jobs';

	let { manager }: { manager: GpuJobsManager } = $props();
</script>

{#if manager.queueError}
	<LoadError what="the GPU queue" detail={manager.queueError} onRetry={() => manager.loadQueue()} />
{:else if manager.queuedOnPage.length === 0}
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

{#if manager.skippedCount > 0}
	<section aria-labelledby="skipped">
		<div class="mb-2 flex items-baseline justify-between gap-2">
			<h3 id="skipped" class="type-row">
				Skipped
				<span class="ml-1 font-normal text-muted-foreground tabular-nums">
					{manager.skippedCount}
				</span>
			</h3>
			<a href={settingsPath(SettingsSection.TRANSCODE)} class="type-meta hover:underline">
				Transcode settings
			</a>
		</div>
		<dl class="type-meta grid grid-cols-[1fr_auto] gap-x-3 gap-y-1.5">
			{#each manager.skipReasons as reason (reason)}
				<dt>{SKIP_LABELS[reason]}</dt>
				<dd class="text-right tabular-nums">{manager.skipped[reason]}</dd>
			{/each}
		</dl>
	</section>
{/if}
