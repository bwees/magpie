<script lang="ts">
	import { onMount } from 'svelte';
	import { NAMING_EXAMPLES } from '$lib/library/library';
	import { getLive } from '$lib/live/live-client.svelte';
	import ImportRow from '$lib/migration/ImportRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import LibraryScanRows from './LibraryScanRows.svelte';
	import { LibraryScanManager } from './library-scan.svelte';
	import { RootFoldersManager } from './root-folders-manager.svelte';
	import RootFoldersPanel from './RootFoldersPanel.svelte';
	import ScanReviewCard from './ScanReviewCard.svelte';
	import { ScanReviewManager } from './scan-review.svelte';
	import StorageThresholdsCard from './StorageThresholdsCard.svelte';

	const folders = new RootFoldersManager();
	const scan = new LibraryScanManager();
	const review = new ScanReviewManager();
	const live = getLive();

	onMount(() => {
		void folders.load();
		void scan.load();
		void review.load();
		return scan.watch(live, () => void review.load());
	});
</script>

<div class="grid gap-8">
	<section id="root-folders" class="grid scroll-mt-20 gap-3" aria-labelledby="root-folders-title">
		<div class="grid gap-0.5">
			<h2 id="root-folders-title" class="type-section">Root folders</h2>
			<p class="type-meta">
				Imports go to the first folder of their kind. Each folder must exist, be writable, and be
				visible to Jellyfin.
			</p>
		</div>
		<RootFoldersPanel {folders} />
	</section>

	<SettingsGroup title="Existing titles">
		<LibraryScanRows {scan} inReview={review.count} />
		<ImportRow />
	</SettingsGroup>

	<ScanReviewCard {review} />

	<StorageThresholdsCard />

	<SettingsGroup
		id="naming"
		title="Naming"
		description="Files follow Jellyfin's naming. It can't be changed."
	>
		<ul class="grid gap-1 px-4 py-4 sm:px-5">
			{#each NAMING_EXAMPLES as example (example)}
				<li><code class="font-mono text-xs break-all">{example}</code></li>
			{/each}
		</ul>
	</SettingsGroup>
</div>
