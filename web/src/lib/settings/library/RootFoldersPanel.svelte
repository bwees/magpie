<script lang="ts">
	import FolderPlus from '@lucide/svelte/icons/folder-plus';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import * as Select from '$lib/components/ui/select';
	import { KIND_LABELS, LINK_LABELS, LinkMode, MediaKind } from '$lib/library/library';
	import type { RootFolderResponse } from '$lib/sdk';
	import { cn } from '$lib/utils';
	import type { RootFoldersManager } from './root-folders-manager.svelte';
	import { canRemove, folderUse, removeEffect } from './root-folders';

	let { folders }: { folders: RootFoldersManager } = $props();

	const LINK_TONES: Record<string, StatusTone> = {
		[LinkMode.HARDLINK]: StatusTone.DONE,
		[LinkMode.COPY]: StatusTone.WAITING,
		[LinkMode.UNKNOWN]: StatusTone.INFO
	};

	function linkHint(folder: RootFolderResponse): string {
		switch (folder.link) {
			case LinkMode.HARDLINK:
				return 'Same filesystem as the downloads: seeding imports take no extra space.';
			case LinkMode.COPY:
				return 'Different filesystem from the downloads: seeding imports are copied.';
		}
		return 'Unknown until Magpie can see qBittorrent’s download folder.';
	}

	const pending = $derived(folders.pendingRemove);
</script>

<LoadState
	block={{ status: folders.status, error: folders.error, empty: false }}
	what="root folders"
	empty=""
	onRetry={() => folders.load()}
>
	<div class="divide-y overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
		{#if folders.check?.downloadPath}
			<p class="type-meta px-4 py-3 sm:px-5">
				qBittorrent downloads to <code class="font-mono break-all text-foreground"
					>{folders.check.downloadPath}</code
				>.
			</p>
		{/if}
		{#if folders.check?.problem}
			<p class={cn('px-4 py-3 text-sm sm:px-5', TONE_SOFT[StatusTone.WAITING])}>
				{folders.check.problem}
			</p>
		{/if}
		{#if folders.folders.length === 0}
			<p class="type-meta px-4 py-3 sm:px-5">
				No root folders yet. Add one for movies and one for TV.
			</p>
		{:else}
			<ul class="divide-y" aria-label="Root folders">
				{#each folders.folders as folder (folder.id)}
					{@const use = folderUse(folder)}
					<li class="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:px-5">
						<div class="grid min-w-0 flex-1 gap-1">
							<div class="flex flex-wrap items-center gap-2">
								<code class="font-mono text-sm break-all">{folder.path}</code>
								<Badge
									variant="outline"
									class={cn('border-transparent', TONE_SOFT[StatusTone.INFO])}
								>
									{KIND_LABELS[folder.kind] ?? folder.kind}
								</Badge>
								<Badge
									variant="outline"
									class={cn('border-transparent', TONE_SOFT[LINK_TONES[folder.link]])}
								>
									{LINK_LABELS[folder.link] ?? folder.link}
								</Badge>
							</div>
							<p class="type-meta">{linkHint(folder)}</p>
							{#if use}
								<p class="type-meta">{use}</p>
							{/if}
						</div>
						<Button
							variant="ghost"
							class="self-start text-destructive hover:text-destructive sm:self-center"
							disabled={!canRemove(folder) || folders.removing.has(folder.id)}
							onclick={() => folders.askRemove(folder)}
						>
							Remove
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
		<form
			class="grid gap-2 px-4 py-3 sm:px-5"
			onsubmit={(event) => {
				event.preventDefault();
				folders.add();
			}}
		>
			<div class="flex flex-col gap-2 sm:flex-row">
				<Select.Root
					type="single"
					value={folders.newKind}
					onValueChange={(value) => (folders.newKind = value as MediaKind)}
				>
					<Select.Trigger class="w-full sm:w-32" aria-label="Kind of titles">
						{KIND_LABELS[folders.newKind]}
					</Select.Trigger>
					<Select.Content>
						{#each Object.values(MediaKind) as kind (kind)}
							<Select.Item value={kind} label={KIND_LABELS[kind]} />
						{/each}
					</Select.Content>
				</Select.Root>
				<Input
					class="font-mono sm:flex-1"
					placeholder="/media/movies"
					aria-label="Root folder path"
					aria-invalid={folders.addError ? true : undefined}
					bind:value={folders.newPath}
				/>
				<Button type="submit" variant="outline" disabled={folders.adding}>
					<FolderPlus />Add folder
				</Button>
			</div>
			{#if folders.addError}
				<span class="text-sm text-destructive" role="alert">{folders.addError}</span>
			{/if}
		</form>
	</div>
</LoadState>

<ConfirmDialog
	open={pending !== undefined}
	title="Remove {pending?.path}?"
	effect={pending ? removeEffect(pending) : ''}
	confirmLabel="Remove folder"
	cancelLabel="Keep folder"
	busy={pending !== undefined && folders.removing.has(pending.id)}
	onConfirm={() => folders.confirmRemove()}
	onCancel={() => folders.cancelRemove()}
/>
