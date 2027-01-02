<script lang="ts">
	import Info from '@lucide/svelte/icons/info';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import DetailPopover from '$lib/components/DetailPopover.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import type { MediaFileResponse } from '$lib/sdk';
	import { formatSize } from '$lib/format';
	import FileSubtitles from '$lib/subtitles/FileSubtitles.svelte';
	import {
		audioTracks,
		baseName,
		episodeLabel,
		FILE_SECTION_HEADING,
		formatDuration,
		videoSummary
	} from './library';
	import { CutoffState, type TitleFiles } from './title-files.svelte';

	let {
		file,
		files,
		manageFiles
	}: {
		file: MediaFileResponse;
		files: TitleFiles;
		/** Shows the file's name, its cutoff, and the delete and subtitle actions. */
		manageFiles: boolean;
	} = $props();

	const CUTOFF_BADGES: Record<CutoffState, { label: string; class: string } | undefined> = {
		[CutoffState.MET]: { label: 'Meets cutoff', class: 'border-status-done/50 text-status-done' },
		[CutoffState.UPGRADING]: {
			label: 'Below cutoff · upgrading',
			class: 'border-status-waiting/50 text-status-waiting'
		},
		[CutoffState.KEPT]: { label: 'Below cutoff · not upgrading', class: 'text-muted-foreground' },
		[CutoffState.UNKNOWN]: undefined
	};

	const cutoff = $derived(files.cutoff.get(file.id));
	const cutoffBadge = $derived(CUTOFF_BADGES[files.cutoffOf(file)]);
	const video = $derived(videoSummary(file));
	const audio = $derived(audioTracks(file));
</script>

<article class="rounded-xl border bg-card">
	<div class="flex items-start gap-2 py-3 pr-2 pl-4">
		<div class="grid min-w-0 flex-1 gap-1">
			<span class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
				<span class="type-section">{file.quality.name}</span>
				<span class="type-meta tabular-nums">
					{formatSize(file.size)}
					{#if file.mediaInfo.durationSeconds > 0}
						· {formatDuration(file.mediaInfo.durationSeconds)}
					{/if}
				</span>
				{#if manageFiles && cutoffBadge}
					<Badge variant="outline" class={cutoffBadge.class}>{cutoffBadge.label}</Badge>
				{/if}
			</span>
			<span class="flex min-w-0 items-baseline gap-2">
				{#if file.episodes.length > 0}
					<span class="type-meta shrink-0 tabular-nums">{episodeLabel(file.episodes)}</span>
				{/if}
				{#if manageFiles}
					<span class="truncate font-mono text-xs text-muted-foreground" title={file.path}
						>{baseName(file.path)}</span
					>
				{/if}
			</span>
		</div>
		{#if manageFiles}
			<DetailPopover class="w-96 max-w-[calc(100vw-2rem)]">
				{#snippet trigger(props)}
					<Button
						{...props}
						variant="ghost"
						size="icon-sm"
						class="shrink-0 text-muted-foreground"
						aria-label="File details"
					>
						<Info />
					</Button>
				{/snippet}
				<dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-xs">
					<dt class="text-muted-foreground">Path</dt>
					<dd class="font-mono break-all">{file.path}</dd>
					{#if file.releaseName}
						<dt class="text-muted-foreground">Release</dt>
						<dd class="font-mono break-all">{file.releaseName}</dd>
					{/if}
					{#if cutoff}
						<dt class="text-muted-foreground">CF score</dt>
						<dd class="tabular-nums">{cutoff.cfScore}</dd>
					{/if}
					<dt class="text-muted-foreground">Imported</dt>
					<dd><RelativeTime at={file.importedAt} /></dd>
				</dl>
			</DetailPopover>
			<Button
				variant="ghost"
				size="sm"
				class="shrink-0 text-muted-foreground hover:text-destructive"
				disabled={files.deleting.has(file.id)}
				onclick={() => files.askDelete(file)}
			>
				<Trash2 />Delete file
			</Button>
		{/if}
	</div>

	<div class="grid gap-4 border-t px-4 py-3">
		{#if file.renameProblem}
			<p class="flex items-start gap-1.5 text-xs text-status-waiting" role="status">
				<TriangleAlert class="mt-px size-3.5 shrink-0" />
				Kept its old name after the episode order changed. {file.renameProblem}
			</p>
		{/if}
		{#if video || audio.length > 0}
			<div class="grid gap-4 sm:grid-cols-2">
				{#if video}
					<section class="grid content-start gap-1">
						<h3 class={FILE_SECTION_HEADING}>Video</h3>
						<p class="text-sm text-muted-foreground">{video}</p>
					</section>
				{/if}
				{#if audio.length > 0}
					<section class="grid content-start gap-1">
						<h3 class={FILE_SECTION_HEADING}>Audio</h3>
						<ul class="text-sm text-muted-foreground">
							{#each audio as track, i (i)}
								<li>{track}</li>
							{/each}
						</ul>
					</section>
				{/if}
			</div>
		{/if}
		<FileSubtitles fileId={file.id} {manageFiles} />
	</div>
</article>
