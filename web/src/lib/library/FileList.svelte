<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import type { MediaFileResponse } from '$lib/sdk';
	import FileCard from './FileCard.svelte';
	import type { TitleFiles } from './title-files.svelte';

	let {
		files,
		manageFiles,
		list = files.files
	}: {
		files: TitleFiles;
		manageFiles: boolean;
		/** The files to show; all of the title's by default. */
		list?: MediaFileResponse[];
	} = $props();

	const SKELETON_CARDS = 2;
</script>

{#if files.status === LoadStatus.LOADING}
	<div class="grid gap-2" aria-busy="true" aria-label="Loading files">
		{#each { length: SKELETON_CARDS }, i (i)}
			<Skeleton class="h-16 w-full rounded-xl" />
		{/each}
	</div>
{:else if files.status === LoadStatus.ERROR}
	<LoadError what="the files" detail={files.error} onRetry={() => files.load()} />
{:else if list.length === 0}
	<EmptyState>No file yet. The file shows here after the import.</EmptyState>
{:else}
	<div class="grid gap-2">
		{#each list as file (file.id)}
			<FileCard {file} {files} {manageFiles} />
		{/each}
	</div>
{/if}

{#if files.confirmingDelete && list.some((file) => file.id === files.confirmingDelete?.id)}
	<ConfirmDialog
		open
		title="Delete this file?"
		effect="Magpie deletes the video and its subtitles from disk. A monitored title is searched for again in the next missing sweep."
		confirmLabel="Delete file"
		onConfirm={() => files.confirmDelete()}
		onCancel={() => files.cancelDelete()}
	>
		<p class="font-mono text-xs break-all">{files.confirmingDelete.path}</p>
	</ConfirmDialog>
{/if}
