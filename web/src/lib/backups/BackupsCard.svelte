<script lang="ts">
	import { onMount } from 'svelte';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatSize } from '$lib/format';
	import { LoadStatus } from '$lib/load-status';
	import {
		BACKUP_KIND_LABELS,
		BackupKind,
		BackupsState,
		restoreSummary
	} from './backups-state.svelte';

	const SKELETON_ROWS = 3;
	const dateFormat = new Intl.DateTimeFormat(undefined, {
		dateStyle: 'medium',
		timeStyle: 'short'
	});

	const backups = new BackupsState();

	onMount(() => {
		backups.load();
	});
</script>

<Card.Root>
	<Card.Header>
		<Card.Title>Database backups</Card.Title>
		<Card.Description>A daily snapshot, plus one before every upgrade and restore.</Card.Description
		>
		<Card.Action>
			<Button
				size="sm"
				variant="outline"
				disabled={backups.creating || backups.status !== LoadStatus.READY || backups.restarting}
				onclick={() => backups.create()}
			>
				{backups.creating ? 'Backing up…' : 'Back up now'}
			</Button>
		</Card.Action>
	</Card.Header>
	<Card.Content>
		{#if backups.restarting}
			<p class="flex items-center gap-2 text-sm" role="status">
				<LoaderCircle class="size-4 animate-spin motion-reduce:animate-none" />
				Magpie is restarting with the backup. The page reloads when it is back.
			</p>
		{:else if backups.status === LoadStatus.LOADING}
			<div class="grid gap-2" aria-busy="true">
				{#each { length: SKELETON_ROWS }, row (row)}
					<Skeleton class="h-10 w-full" />
				{/each}
			</div>
		{:else if backups.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-3">
				<p class="text-sm text-destructive">{backups.error}</p>
				<Button size="sm" variant="outline" onclick={() => backups.load()}>Retry</Button>
			</div>
		{:else if backups.backups.length === 0}
			<p class="text-sm text-muted-foreground">No backups yet.</p>
		{:else}
			<ul class="divide-y rounded-lg border text-sm">
				{#each backups.backups as backup (backup.name)}
					<li class="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
						<span class="min-w-0 flex-1 basis-full sm:basis-auto">
							<span class="block truncate">{dateFormat.format(new Date(backup.createdAt))}</span>
							<span class="block truncate font-mono text-xs text-muted-foreground">
								{backup.name} · {formatSize(backup.size)}
							</span>
						</span>
						<Badge variant="outline">{BACKUP_KIND_LABELS[backup.kind as BackupKind]}</Badge>
						<Button
							size="sm"
							variant="ghost"
							class="ml-auto"
							disabled={backups.restoring !== undefined}
							onclick={() => backups.askToRestore(backup)}
						>
							Restore
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</Card.Content>
</Card.Root>

<ConfirmDialog
	open={backups.confirming !== undefined}
	title="Restore this backup?"
	effect="Magpie restarts with this backup. Changes since then are lost. Magpie keeps the current database as a backup first."
	confirmLabel="Restore"
	onConfirm={() => backups.restoreConfirmed()}
	onCancel={() => backups.cancelRestore()}
>
	{#if backups.confirming}
		<p class="rounded-lg border p-3 text-sm">{restoreSummary(backups.confirming)}</p>
	{/if}
</ConfirmDialog>
