<script lang="ts">
	import type { StorageDiskResponse } from '$lib/sdk';

	import { diskShares, formatStorageSize as formatSize } from './storage';

	let { disks }: { disks: StorageDiskResponse[] } = $props();

	const percent = (share: number) => `${(share * 100).toFixed(2)}%`;
</script>

{#if disks.length > 0}
	<div class="grid gap-4 md:grid-cols-2">
		{#each disks as disk (disk.paths.join())}
			{@const shares = diskShares(disk)}
			<section class="flex flex-col gap-2 rounded-xl border bg-card p-4" aria-label="Disk usage">
				<div class="flex flex-wrap items-baseline justify-between gap-2 text-sm">
					<span class="min-w-0 font-mono break-all">{disk.paths.join(' · ')}</span>
					{#if !disk.error}
						<span class="text-muted-foreground tabular-nums">
							{formatSize(shares.usedBytes)} of {formatSize(disk.totalBytes)}
						</span>
					{/if}
				</div>
				{#if disk.error}
					<p class="text-sm text-destructive">{disk.error}</p>
				{:else}
					<div class="flex h-2.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
						<div class="bg-primary" style:width={percent(shares.magpie)}></div>
						<div class="bg-foreground/30" style:width={percent(shares.other)}></div>
					</div>
					<div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground tabular-nums">
						<span class="flex items-center gap-1.5">
							<span class="size-2 rounded-full bg-primary"></span>Magpie {formatSize(
								disk.magpieBytes
							)}
						</span>
						<span class="flex items-center gap-1.5">
							<span class="size-2 rounded-full bg-foreground/30"></span>Other {formatSize(
								shares.otherBytes
							)}
						</span>
						<span>Free {formatSize(disk.freeBytes)}</span>
					</div>
				{/if}
			</section>
		{/each}
	</div>
{/if}
