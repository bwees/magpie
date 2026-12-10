<script lang="ts">
	import { untrack } from 'svelte';
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import RotateCw from '@lucide/svelte/icons/rotate-cw';
	import * as Alert from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { getLive } from '$lib/live/live-client.svelte';
	import { SettingsSection, settingsPath } from '$lib/settings/sections';
	import QualityBar from './QualityBar.svelte';
	import ReleaseSheet from './ReleaseSheet.svelte';
	import ReleaseTable from './ReleaseTable.svelte';
	import SizeHistogram from './SizeHistogram.svelte';
	import TrackerPill from './TrackerPill.svelte';
	import { InteractiveSearch, SearchPhase } from './interactive-search.svelte';
	import { ReleaseFilter } from './release-filter.svelte';
	import type { SearchTarget } from './search-target';

	let { target, open = $bindable(false) }: { target: SearchTarget; open?: boolean } = $props();

	const live = getLive();
	const search = new InteractiveSearch(live);
	const filter = new ReleaseFilter(search);
	const indexersPath = settingsPath(SettingsSection.INDEXERS);
	const loading = $derived(search.phase === SearchPhase.STARTING && !search.profile);

	function start() {
		filter.reset();
		void search.start(target);
	}

	$effect(() => {
		if (!open) return;
		untrack(start);
		return () => search.stop();
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content
		class="top-[env(safe-area-inset-top)] flex h-[calc(100dvh-env(safe-area-inset-top))] w-screen max-w-none translate-y-0 flex-col gap-0 rounded-none p-0 sm:max-w-none md:top-1/2 md:h-[90vh] md:w-[94vw] md:max-w-4xl md:-translate-y-1/2 md:rounded-xl"
		onOpenAutoFocus={(event) => event.preventDefault()}
	>
		<div class="flex flex-col gap-3 border-b px-4 py-3 md:px-6 md:py-4">
			<div class="flex flex-wrap items-center gap-3 pr-8">
				<Dialog.Title class="w-full truncate text-lg md:w-auto md:flex-1">
					Search · {target.label}
				</Dialog.Title>
				<Dialog.Description class="sr-only">
					Releases from every indexer, as they arrive. Filter by resolution and size, then grab one.
				</Dialog.Description>
				<TrackerPill {search} />
				<Button
					size="sm"
					variant="outline"
					class="ml-auto md:ml-0"
					disabled={search.phase === SearchPhase.STARTING}
					onclick={start}
				>
					<RotateCw /><span class="hidden sm:inline">Search again</span>
				</Button>
			</div>
			{#if !loading && search.phase !== SearchPhase.FAILED}
				<QualityBar {filter} />
				{#if search.releases.length > 0}
					<SizeHistogram {filter} />
				{/if}
			{/if}
		</div>
		<div class="min-h-0 flex-1 overflow-y-auto pb-[env(safe-area-inset-bottom)]">
			{#if search.phase === SearchPhase.FAILED}
				<Alert.Root variant="destructive" class="m-4 w-auto md:m-6">
					<CircleAlert />
					<Alert.Title>The search didn't run</Alert.Title>
					<Alert.Description>{search.error}</Alert.Description>
				</Alert.Root>
			{:else if loading}
				<div class="flex flex-col gap-3 p-4 md:p-6" aria-busy="true">
					<Skeleton class="h-9 w-full" />
					<Skeleton class="h-12 w-full" />
					<Skeleton class="h-12 w-full" />
				</div>
			{:else}
				{#if search.allFailed}
					<Alert.Root variant="destructive" class="m-4 w-auto md:m-6">
						<CircleAlert />
						<Alert.Title>No trackers answered. Check Prowlarr</Alert.Title>
						<Alert.Description>
							<a class="underline" href={indexersPath}>Open Settings → Indexers</a>
						</Alert.Description>
					</Alert.Root>
				{:else if search.noIndexers}
					<Alert.Root class="m-4 w-auto md:m-6">
						<CircleAlert />
						<Alert.Title>No indexer can search this title</Alert.Title>
						<Alert.Description>
							<a class="underline" href={indexersPath}>Add indexers in Prowlarr, then sync them</a>
						</Alert.Description>
					</Alert.Root>
				{/if}
				<ReleaseTable {search} {filter} />
			{/if}
		</div>
	</Dialog.Content>
</Dialog.Root>

<ReleaseSheet {search} {filter} />
