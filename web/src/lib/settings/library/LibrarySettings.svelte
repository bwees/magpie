<script lang="ts">
	import { onMount } from 'svelte';
	import * as Card from '$lib/components/ui/card';
	import { NAMING_EXAMPLES } from '$lib/library/library';
	import { getLive } from '$lib/live/live-client.svelte';
	import LibraryScanCard from './LibraryScanCard.svelte';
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

<div class="grid gap-6">
	<section class="grid gap-3" aria-labelledby="root-folders-title">
		<div class="grid gap-0.5">
			<h3 id="root-folders-title" class="type-section">Root folders</h3>
			<p class="type-meta">
				Imports go to the first folder of their kind. Each folder must exist, be writable, and be
				visible to Jellyfin.
			</p>
		</div>
		<RootFoldersPanel {folders} />
	</section>

	<LibraryScanCard {scan} inReview={review.count} />

	<ScanReviewCard {review} />

	<StorageThresholdsCard />

	<Card.Root>
		<Card.Header>
			<Card.Title>Naming</Card.Title>
			<Card.Description>Files follow Jellyfin's naming. It can't be changed.</Card.Description>
		</Card.Header>
		<Card.Content>
			<ul class="grid gap-1">
				{#each NAMING_EXAMPLES as example (example)}
					<li><code class="font-mono text-xs break-all">{example}</code></li>
				{/each}
			</ul>
		</Card.Content>
	</Card.Root>
</div>
