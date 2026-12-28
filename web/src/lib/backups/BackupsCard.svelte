<script lang="ts">
	import { onMount } from 'svelte';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatSize } from '$lib/format';
	import { LoadStatus } from '$lib/load-status';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import {
		BACKUP_KIND_LABELS,
		BackupKind,
		BackupsState,
		restoreSummary
	} from './backups-state.svelte';

	const SKELETON_ROWS = 3;

	const backups = new BackupsState();

	onMount(() => {
		backups.load();
	});
</script>

<SettingsGroup
	title="Database"
	description="A daily snapshot, plus one before every upgrade and restore."
>
	{#snippet action()}
		<Button
			size="sm"
			variant="outline"
			disabled={backups.creating || backups.status !== LoadStatus.READY || backups.restarting}
			onclick={() => backups.create()}
		>
			{backups.creating ? 'Backing up…' : 'Back up now'}
		</Button>
	{/snippet}
	{#if backups.restarting}
		<p class="flex items-center gap-2 px-4 py-4 text-sm sm:px-5" role="status">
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
		<div class="flex flex-wrap items-center gap-3 px-4 py-4 sm:px-5">
			<p class="text-sm text-destructive">{backups.error}</p>
			<Button size="sm" variant="outline" onclick={() => backups.load()}>Retry</Button>
		</div>
	{:else if backups.backups.length === 0}
		<p class="px-4 py-4 text-sm text-muted-foreground sm:px-5">No backups yet.</p>
	{:else}
		<ul class="divide-y text-sm">
			{#each backups.backups as backup (backup.name)}
				<li class="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 sm:px-5">
					<span class="min-w-0 flex-1 basis-full sm:basis-auto">
						<RelativeTime at={backup.createdAt} class="block truncate" />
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
</SettingsGroup>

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
