<script lang="ts">
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { StatusSize } from '$lib/components/status';
	import { airDateLabel, episodeCode } from '$lib/catalog/episodes';
	import { ImageWidth, sizedImage, titlePath } from '$lib/catalog/images';
	import { seriesStatus } from '$lib/catalog/library-status';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import { formatSize } from '$lib/format';
	import CoverageBar from './CoverageBar.svelte';
	import { SERIES_STATUS_LABELS, episodeCoverage, type SeriesRow } from './tv-page.svelte';

	let {
		row,
		profileName,
		coverageLoading
	}: { row: SeriesRow; profileName?: string; coverageLoading: boolean } = $props();

	const NO_VALUE = '—';

	const title = $derived(row.title);
	const counts = $derived(episodeCoverage(row));
	const status = $derived(seriesStatus(row.coverage));
	const meta = $derived(
		[
			title.year || undefined,
			SERIES_STATUS_LABELS[title.seriesStatus],
			`${title.seasonCount} season${title.seasonCount === 1 ? '' : 's'}`,
			profileName
		]
			.filter(Boolean)
			.join(' · ')
	);
	const next = $derived(
		title.nextEpisode
			? `${episodeCode(title.nextEpisode.season, title.nextEpisode.number)} · ${airDateLabel(title.nextEpisode.airDate)}`
			: NO_VALUE
	);
</script>

<div class="relative flex w-full items-center gap-4 px-4 py-3 transition-colors hover:bg-muted/40">
	<PosterImage
		src={sizedImage(title.images.poster, ImageWidth.THUMB)}
		alt=""
		class="w-10 shrink-0"
	/>
	<div class="min-w-0 flex-1">
		<a
			href={titlePath(title.id)}
			class="type-row block truncate after:absolute after:inset-0 hover:underline">{title.name}</a
		>
		<div class="type-meta truncate">{meta}</div>
	</div>
	<div class="hidden w-48 flex-col gap-1 sm:flex">
		<CoverageBar {row} loading={coverageLoading} />
		{#if row.coverage}
			<span class="type-meta tabular-nums">{counts.have}/{counts.wanted} episodes</span>
		{/if}
	</div>
	<div class="type-meta hidden w-40 text-right lg:block">{next}</div>
	<div class="hidden w-20 text-right text-sm tabular-nums md:block">
		{row.coverage ? formatSize(row.coverage.sizeBytes) : NO_VALUE}
	</div>
	<div class="relative z-10 flex w-6 justify-end">
		{#if status}
			<StatusIcon stage={status.stage} label={status.label} size={StatusSize.SMALL} />
		{/if}
	</div>
</div>
