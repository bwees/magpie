<script lang="ts">
	import type { StorageDiskResponse } from '$lib/sdk';
	import { formatSize } from '$lib/format';
	import { cn } from '$lib/utils';
	import { SECTION_LABELS, StorageSection, diskShares, type SuggestionSummary } from './storage';

	let { summary, disks }: { summary: SuggestionSummary; disks: StorageDiskResponse[] } = $props();

	const SEGMENT_CLASSES: Partial<Record<StorageSection, string>> = {
		[StorageSection.NEVER_WATCHED]: 'bg-primary',
		[StorageSection.STALE]: 'bg-primary/60',
		[StorageSection.FINISHED_SEASON]: 'bg-primary/30'
	};

	const FULL_PERCENT = 100;
	const PERCENT_DIGITS = 2;
	const percent = (share: number) => `${(share * FULL_PERCENT).toFixed(PERCENT_DIGITS)}%`;
</script>

<section class="grid overflow-hidden rounded-xl border bg-card md:grid-cols-[3fr_2fr]">
	<div class="flex flex-col gap-3 p-4 md:gap-4 md:p-5">
		<div>
			<p class="text-2xl font-semibold md:text-4xl tracking-tight text-primary tabular-nums">
				{formatSize(summary.sizeBytes)}
			</p>
			<p class="type-meta mt-1">
				{#if summary.sizeBytes > 0}
					can be freed · {summary.units}
					{summary.units === 1 ? 'title or season' : 'titles and seasons'} to review
				{:else}
					Nothing to suggest right now
				{/if}
			</p>
		</div>
		{#if summary.sizeBytes > 0}
			<div class="flex h-2.5 gap-0.5 overflow-hidden rounded-full" aria-hidden="true">
				{#each summary.sections as view (view.section)}
					<div
						class={cn('h-full', SEGMENT_CLASSES[view.section])}
						style:width={percent(view.sizeBytes / summary.sizeBytes)}
					></div>
				{/each}
			</div>
			<ul class="type-meta hidden flex-wrap gap-x-5 gap-y-1.5 tabular-nums md:flex">
				{#each summary.sections as view (view.section)}
					<li class="flex items-center gap-1.5">
						<span class={cn('size-2 rounded-full', SEGMENT_CLASSES[view.section])}></span>
						{SECTION_LABELS[view.section]}
						<span class="font-medium text-foreground">{formatSize(view.sizeBytes)}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</div>

	{#if disks.length > 0}
		<div class="flex flex-col justify-center gap-4 border-t p-4 md:border-t-0 md:p-5 md:border-l">
			{#each disks as disk (disk.paths.join())}
				{@const shares = diskShares(disk)}
				<div class="flex flex-col gap-2" role="group" aria-label="Disk usage">
					{#if disk.error}
						<p class="text-sm text-status-action">{disk.error}</p>
					{:else}
						<p class="type-row tabular-nums">
							{formatSize(disk.freeBytes)} free
							<span class="font-normal text-muted-foreground">
								of {formatSize(disk.totalBytes)}
							</span>
						</p>
						<div class="flex h-2 overflow-hidden rounded-full bg-muted" aria-hidden="true">
							<div class="bg-primary" style:width={percent(shares.magpie)}></div>
							<div class="bg-foreground/30" style:width={percent(shares.other)}></div>
						</div>
						<div class="type-meta hidden flex-wrap gap-x-4 gap-y-1 tabular-nums md:flex">
							<span class="flex items-center gap-1.5">
								<span class="size-2 rounded-full bg-primary"></span>Magpie
								{formatSize(disk.magpieBytes)}
							</span>
							<span class="flex items-center gap-1.5">
								<span class="size-2 rounded-full bg-foreground/30"></span>Other
								{formatSize(shares.otherBytes)}
							</span>
						</div>
					{/if}
					<p
						class="hidden truncate font-mono text-xs text-muted-foreground md:block"
						title={disk.paths.join(' · ')}
					>
						{disk.paths.join(' · ')}
					</p>
				</div>
			{/each}
		</div>
	{/if}
</section>
