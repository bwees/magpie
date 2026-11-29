<script lang="ts">
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
	import X from '@lucide/svelte/icons/x';
	import * as AlertDialog from '$lib/components/ui/alert-dialog';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { AGENTS_PATH } from '$lib/home/needs-you.svelte';
	import { IMPORT_STATUS_LABELS, ImportStatus } from '$lib/library/library';
	import MapFilesDialog from '$lib/library/MapFilesDialog.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { attemptLabel, jobName, kindLabel } from '$lib/transcode/gpu-jobs';
	import { formatWhen } from './format';
	import type { ActivityBoard } from './activity-board.svelte';
	import { NEEDS_YOU_ANCHOR } from './activity-links';

	let { board }: { board: ActivityBoard } = $props();

	const SKELETON_ROWS = 2;

	const imports = $derived(board.imports);
	const jobs = $derived(board.jobs);
	const loading = $derived(
		imports.status === LoadStatus.LOADING || jobs.status === LoadStatus.LOADING
	);
	const sources = $derived([imports, jobs]);
	const failedSources = $derived(sources.filter((source) => source.status === LoadStatus.ERROR));
</script>

{#snippet marker(failed: boolean)}
	{#if failed}
		<CircleAlert class="size-4 shrink-0 text-destructive" aria-label="Failure" />
	{:else}
		<span class="size-2 shrink-0 rounded-full bg-primary" aria-label="Action wanted"></span>
	{/if}
{/snippet}

<section id={NEEDS_YOU_ANCHOR} aria-labelledby="needs-you-heading" class="scroll-mt-6">
	<h2 id="needs-you-heading" class="mb-3 flex items-center gap-2 text-sm font-semibold">
		Needs you
		{#if board.needsYouCount > 0}
			<Badge class="tabular-nums">{board.needsYouCount}</Badge>
		{/if}
	</h2>

	{#if loading}
		<div class="flex flex-col gap-2" aria-busy="true" aria-label="Loading what needs you">
			{#each { length: SKELETON_ROWS }, i (i)}
				<Skeleton class="h-12 w-full rounded-lg" />
			{/each}
		</div>
	{:else if board.needsYouCount === 0 && failedSources.length === 0}
		<p class="rounded-xl border border-dashed p-6 text-center text-sm text-muted-foreground">
			All clear. Imports and GPU jobs that stop show up here.
		</p>
	{:else}
		<ul class="divide-y rounded-xl border">
			{#each failedSources as source (source)}
				<li
					class="flex flex-wrap items-center justify-between gap-3 px-3 py-2.5 text-sm"
					role="alert"
				>
					<span class="text-destructive">{source.error}</span>
					<Button variant="outline" size="sm" onclick={() => source.load()}>Retry</Button>
				</li>
			{/each}

			{#each imports.imports as imp (imp.download)}
				{@const busy = imports.busy.has(imp.download)}
				{@const failed = imp.status === ImportStatus.FAILED}
				<li class="flex flex-col gap-2 px-3 py-2.5 sm:flex-row sm:items-center sm:gap-3">
					<div class="flex min-w-0 flex-1 items-start gap-3">
						<div class="mt-1.5 hidden sm:block">{@render marker(failed)}</div>
						<div class="min-w-0 flex-1">
							<div class="flex min-w-0 items-center gap-2">
								<span class="truncate text-sm font-medium">{imp.titleName}</span>
								<Badge variant={failed ? 'destructive' : 'secondary'}>
									Import · {IMPORT_STATUS_LABELS[imp.status] ?? imp.status}
								</Badge>
							</div>
							<p class="text-xs break-words text-muted-foreground">{imp.reason}</p>
							<p class="truncate font-mono text-xs text-muted-foreground" title={imp.releaseName}>
								{imp.releaseName} · {formatWhen(imp.updatedAt)}
							</p>
						</div>
					</div>
					<div class="flex flex-wrap gap-2 sm:justify-end">
						<Button size="sm" disabled={busy} onclick={() => imports.openMapping(imp)}>
							Map files
						</Button>
						<Button size="sm" variant="outline" disabled={busy} onclick={() => imports.retry(imp)}>
							Retry
						</Button>
						<Button
							size="sm"
							variant="outline"
							disabled={busy}
							onclick={() => imports.askRemove(imp)}
						>
							Remove & blocklist
						</Button>
					</div>
				</li>
			{/each}

			{#each jobs.failed as job (job.id)}
				{@const busy = jobs.busy.has(job.id)}
				<li class="flex flex-col gap-2 px-3 py-2.5 sm:flex-row sm:items-center sm:gap-3">
					<div class="flex min-w-0 flex-1 items-start gap-3">
						<div class="mt-1 hidden sm:block">{@render marker(true)}</div>
						<div class="min-w-0 flex-1">
							<div class="flex min-w-0 items-center gap-2">
								<span class="truncate text-sm font-medium">{jobName(job)}</span>
								<Badge variant="destructive">GPU job failed</Badge>
							</div>
							<p class="text-xs break-words text-destructive">
								{job.error || 'No reason recorded'}
							</p>
							<p class="text-xs text-muted-foreground">
								{kindLabel(job)} · {attemptLabel(job)}{job.agentName ? ` · ${job.agentName}` : ''}
							</p>
						</div>
					</div>
					<div class="flex items-center gap-1 sm:justify-end">
						<Button variant="outline" size="sm" disabled={busy} onclick={() => jobs.retry(job)}>
							<RotateCcw />
							Retry
						</Button>
						<Button
							size="icon-sm"
							variant="ghost"
							title="Dismiss"
							aria-label={`Dismiss ${jobName(job)}`}
							disabled={busy}
							onclick={() => jobs.dismiss(job)}
						>
							<X />
						</Button>
					</div>
				</li>
			{/each}

			{#if jobs.waitingForAgent > 0}
				<li class="flex flex-col gap-2 px-3 py-2.5 sm:flex-row sm:items-center sm:gap-3">
					<div class="flex min-w-0 flex-1 items-start gap-3">
						<div class="mt-1.5 hidden sm:block">{@render marker(false)}</div>
						<div class="min-w-0 flex-1">
							<p class="text-sm font-medium">
								{jobs.waitingForAgent}
								{jobs.waitingForAgent === 1 ? 'file waits' : 'files wait'} for a capable agent
							</p>
							<p class="text-xs text-muted-foreground">
								No agent has passed a test encode for the transcode target. These files queue as
								soon as one does.
							</p>
						</div>
					</div>
					<Button size="sm" variant="outline" href={AGENTS_PATH} class="self-start sm:self-center">
						View agents
					</Button>
				</li>
			{/if}
		</ul>
	{/if}
</section>

<MapFilesDialog manager={imports} />

<AlertDialog.Root
	open={imports.confirmingRemove !== undefined}
	onOpenChange={(open) => {
		if (!open) imports.cancelRemove();
	}}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Remove and blocklist this release?</AlertDialog.Title>
			<AlertDialog.Description>
				Magpie deletes the download with its files, blocklists the release and looks for another.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<p class="font-mono text-xs break-all">{imports.confirmingRemove?.releaseName}</p>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class="bg-destructive text-white hover:bg-destructive/90"
				onclick={() => imports.confirmRemove()}
			>
				Remove & blocklist
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
