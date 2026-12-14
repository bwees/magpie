<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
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

<LoadState
	block={{ status: files.status, error: files.error, empty: list.length === 0 }}
	what="the files"
	empty="No file yet. The file shows here after the import."
	onRetry={() => files.load()}
	rows={SKELETON_CARDS}
	rowClass="h-16 rounded-xl"
>
	<div class="grid gap-2">
		{#each list as file (file.id)}
			<FileCard {file} {files} {manageFiles} />
		{/each}
	</div>
</LoadState>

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
