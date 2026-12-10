<script lang="ts">
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import LoadState from '$lib/components/LoadState.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import StatusIcon from '$lib/components/StatusIcon.svelte';
	import { StatusStage, StatusTone, STAGE_STYLES, TONE_SOFT } from '$lib/components/status';
	import { showUndoToast } from '$lib/components/undo-toast';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { formatClockTime, formatSize, formatSpeed } from '$lib/format';
	import { LoadStatus } from '$lib/load-status';

	/** A hidden route for the screen tests: every shared part of the design system on one page. */

	const MINUTE_MS = 60_000;
	const HOUR_MS = 60 * MINUTE_MS;
	const DAY_MS = 24 * HOUR_MS;
	const SKELETON_ROWS = 3;

	const now = Date.now();
	const ago = (ms: number) => new Date(now - ms).toISOString();

	const TYPE_SCALE = [
		{ sample: 'Movies', name: 'Page title', spec: '24 px semibold', class: 'type-page-title' },
		{ sample: 'Downloads', name: 'Section heading', spec: '16 px semibold', class: 'type-section' },
		{ sample: 'Dune: Part Two', name: 'Row title', spec: '14 px medium', class: 'type-row' },
		{ sample: '2160p · 58.2 GB · 3 min ago', name: 'Meta', spec: '13 px muted', class: 'type-meta' }
	];

	const TONES: { tone: StatusTone; meaning: string }[] = [
		{ tone: StatusTone.ACTION, meaning: 'Needs action now' },
		{ tone: StatusTone.WAITING, meaning: 'Waiting or pending' },
		{ tone: StatusTone.ACQUIRING, meaning: 'Downloading or importing' },
		{ tone: StatusTone.PROCESSING, meaning: 'Subtitles or transcode' },
		{ tone: StatusTone.DONE, meaning: 'Done or available' },
		{ tone: StatusTone.INFO, meaning: 'Information' }
	];

	const RELATIVE_SAMPLES = [
		3 * MINUTE_MS,
		2 * HOUR_MS,
		DAY_MS,
		4 * DAY_MS,
		20 * DAY_MS,
		400 * DAY_MS
	];
	const SIZE_SAMPLES = [734_003_200, 4_509_715_660, 1_539_316_278_886];
	const SPEED_SAMPLES = [19_084_083, 0, undefined];

	const LOADING = { status: LoadStatus.LOADING, error: '', empty: false };
	const FAILED = {
		status: LoadStatus.ERROR,
		error: 'qBittorrent did not answer at http://qbittorrent:8080 (connection refused).',
		empty: false
	};
	const EMPTY = { status: LoadStatus.READY, error: '', empty: true };

	let confirming = $state(false);
	const noop = () => {};
</script>

<svelte:head>
	<title>Design system · Magpie</title>
</svelte:head>

<h1 class="type-page-title mb-6">Design system</h1>

<div class="grid gap-10 lg:grid-cols-2">
	<section aria-labelledby="type-scale" class="flex flex-col gap-3">
		<h2 id="type-scale" class="type-section">Type scale</h2>
		<ul class="divide-y rounded-xl border bg-card">
			{#each TYPE_SCALE as level (level.name)}
				<li class="flex items-center justify-between gap-4 px-4 py-3">
					<span class={level.class}>{level.sample}</span>
					<span class="type-meta text-right">{level.name} · {level.spec}</span>
				</li>
			{/each}
		</ul>
	</section>

	<section aria-labelledby="status" class="flex flex-col gap-3">
		<h2 id="status" class="type-section">Status</h2>
		<ul class="divide-y rounded-xl border bg-card">
			{#each TONES as { tone, meaning } (tone)}
				<li class="flex items-center justify-between gap-4 px-4 py-3">
					<span class="type-row">{meaning}</span>
					<span
						class="inline-flex h-5 items-center rounded-full px-2 text-xs font-medium {TONE_SOFT[
							tone
						]}"
					>
						{tone.toLowerCase()}
					</span>
				</li>
			{/each}
		</ul>
		<ul class="flex flex-wrap gap-4 rounded-xl border bg-card px-4 py-3" aria-label="Status icons">
			{#each Object.values(StatusStage) as stage (stage)}
				<li class="flex items-center gap-2">
					<StatusIcon {stage} />
					<span class="type-meta">{STAGE_STYLES[stage].label}</span>
				</li>
			{/each}
			<li class="flex items-center gap-2">
				<StatusIcon stage={StatusStage.FAILED} label="Import failed">
					{#snippet detail()}No video file in the download folder.{/snippet}
				</StatusIcon>
				<span class="type-meta">With detail</span>
			</li>
		</ul>
	</section>

	<section aria-labelledby="states" class="flex flex-col gap-3">
		<h2 id="states" class="type-section">Empty, loading and error</h2>
		<LoadState block={EMPTY} what="GPU work" empty="Nothing is running." onRetry={noop}>
			{@render nothing()}
		</LoadState>
		<LoadState block={LOADING} what="downloads" empty="" onRetry={noop}>
			{#snippet skeleton()}
				<div class="flex flex-col gap-2">
					{#each { length: SKELETON_ROWS }, i (i)}
						<Skeleton class="h-10 w-full rounded-lg" />
					{/each}
				</div>
			{/snippet}
			{@render nothing()}
		</LoadState>
		<LoadState block={LOADING} what="downloads" empty="" onRetry={noop}>
			{@render nothing()}
		</LoadState>
		<LoadState block={FAILED} what="downloads" empty="" onRetry={noop}>
			{@render nothing()}
		</LoadState>
	</section>

	<section aria-labelledby="destructive" class="flex flex-col gap-3">
		<h2 id="destructive" class="type-section">Destructive actions</h2>
		<div class="flex flex-wrap gap-2">
			<Button variant="destructive" onclick={() => (confirming = true)}>
				<Trash2 />Delete files…
			</Button>
			<Button
				variant="outline"
				onclick={() => showUndoToast('Dismissed "Aftersun: no release met the profile"', noop)}
			>
				Dismiss with Undo
			</Button>
		</div>
		<ConfirmDialog
			open={confirming}
			title="Delete 3 files from Severance?"
			effect="This frees 12.4 GB. Magpie does not download these episodes again."
			confirmLabel="Delete 3 files"
			onConfirm={() => (confirming = false)}
			onCancel={() => (confirming = false)}
		/>
	</section>

	<section aria-labelledby="formats" class="flex flex-col gap-3">
		<h2 id="formats" class="type-section">Times, sizes and speeds</h2>
		<ul class="divide-y rounded-xl border bg-card">
			{#each RELATIVE_SAMPLES as age (age)}
				<li class="flex justify-between gap-4 px-4 py-2">
					<RelativeTime at={ago(age)} {now} class="type-row" />
					<span class="type-meta">{formatClockTime(ago(age))}</span>
				</li>
			{/each}
			{#each SIZE_SAMPLES as bytes (bytes)}
				<li class="px-4 py-2"><span class="type-row">{formatSize(bytes)}</span></li>
			{/each}
			{#each SPEED_SAMPLES as bps, i (i)}
				<li class="px-4 py-2"><span class="type-row">{formatSpeed(bps)}</span></li>
			{/each}
		</ul>
	</section>
</div>

{#snippet nothing()}{/snippet}
