<script lang="ts">
	import EmptyState from '$lib/components/EmptyState.svelte';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import SkipForward from '@lucide/svelte/icons/skip-forward';
	import X from '@lucide/svelte/icons/x';
	import DetailPopover from '$lib/components/DetailPopover.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import ProgressBar from '$lib/downloads/ProgressBar.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import { SKIP_LABELS } from './transcode-settings';
	import type { GpuJobsManager } from './gpu-jobs-manager.svelte';
	import { StatusTone, TONE_TEXT } from '$lib/components/status';
	import { cn } from '$lib/utils';
	import { detailLabel, isWaiting, jobName, kindLabel, stateLabel } from './gpu-jobs';

	let { manager, onShowQueue }: { manager: GpuJobsManager; onShowQueue: () => void } = $props();

	const SKELETON_ROWS = 2;
</script>

<section aria-labelledby="gpu-work">
	<h2 id="gpu-work" class="mb-3 text-sm font-semibold">
		GPU work
		{#if manager.running.length > 0}
			<span class="ml-1 font-normal text-muted-foreground tabular-nums">
				{manager.running.length} running
			</span>
		{/if}
	</h2>

	{#if manager.status === LoadStatus.LOADING}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading GPU jobs">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-14 w-full rounded-lg" />
			{/each}
		</div>
	{:else if manager.status === LoadStatus.ERROR}
		<div
			class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm"
			role="alert"
		>
			<span class="text-destructive">{manager.error}</span>
			<Button variant="outline" size="sm" onclick={() => manager.load()}>Retry</Button>
		</div>
	{:else}
		{#if manager.running.length === 0}
			<EmptyState>
				Nothing is running. Files queue here once they meet their quality cutoff.
			</EmptyState>
		{:else}
			<ul class="divide-y rounded-xl border">
				{#each manager.running as job (job.id)}
					<li class="flex items-center gap-3 px-3 py-2.5">
						<div class="min-w-0 flex-1">
							<div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-0.5">
								<span class="truncate text-sm font-medium" title={job.fileName}>{jobName(job)}</span
								>
								<span class="truncate text-xs text-muted-foreground">
									{kindLabel(job)}{job.agentName ? ` · ${job.agentName}` : ''}
								</span>
							</div>
							{#if isWaiting(job)}
								<p class={cn('mt-1 text-xs', TONE_TEXT[StatusTone.WAITING])}>
									{stateLabel(job)} · {detailLabel(job, manager.details.get(job.id))}
								</p>
							{:else}
								<div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1">
									<div class="min-w-40 flex-1">
										<ProgressBar
											progress={job.progress}
											label={`${stateLabel(job)} progress for ${jobName(job)}`}
										/>
									</div>
									<span class="text-xs whitespace-nowrap tabular-nums">
										<span class={TONE_TEXT[StatusTone.PROCESSING]}>{stateLabel(job)}</span>
										<span class="text-muted-foreground">
											· {detailLabel(job, manager.details.get(job.id))}</span
										>
									</span>
								</div>
							{/if}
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
		{/if}

		{#if manager.queuedCount > 0 || manager.skipReasons.length > 0}
			<div class="mt-2 flex flex-wrap items-center gap-x-1 gap-y-1">
				{#if manager.queuedCount > 0}
					<Button
						variant="ghost"
						size="sm"
						class="text-muted-foreground tabular-nums"
						onclick={onShowQueue}
					>
						{manager.queuedCount} queued
						{#if manager.backlog > 0}
							<Badge variant="secondary" class="tabular-nums">
								{manager.backlog} from the library backlog
							</Badge>
						{/if}
						<ChevronRight />
					</Button>
				{/if}
				{#if manager.skipReasons.length > 0}
					<DetailPopover class="w-64" align="start">
						{#snippet trigger(props)}
							<Button
								{...props}
								variant="ghost"
								size="sm"
								class="text-muted-foreground tabular-nums"
								aria-label="{manager.skippedCount} files skipped"
							>
								<SkipForward />
								{manager.skippedCount} skipped
							</Button>
						{/snippet}
						<div class="flex flex-col gap-2 text-xs">
							<dl class="grid grid-cols-[1fr_auto] gap-x-3 gap-y-1.5">
								{#each manager.skipReasons as reason (reason)}
									<dt class="text-muted-foreground">{SKIP_LABELS[reason]}</dt>
									<dd class="text-right tabular-nums">{manager.skipped[reason]}</dd>
								{/each}
							</dl>
							<a
								href={settingsPath(SettingsSection.TRANSCODE)}
								class="text-primary underline-offset-4 hover:underline">Transcode settings</a
							>
						</div>
					</DetailPopover>
				{/if}
			</div>
		{/if}
	{/if}
</section>
