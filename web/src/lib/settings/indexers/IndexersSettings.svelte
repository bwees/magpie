<script lang="ts">
	import { onMount } from 'svelte';
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import Rss from '@lucide/svelte/icons/rss';
	import { toast } from 'svelte-sonner';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import * as Alert from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import * as Table from '$lib/components/ui/table';
	import { trackUnsaved } from '$lib/settings/form/settings-form.svelte';
	import NumberField from '$lib/settings/ui/NumberField.svelte';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import IndexerTableRow from './IndexerTableRow.svelte';
	import { LIMITS } from './indexer-settings';
	import { IndexersManager, LoadState } from './indexers-manager.svelte';

	const SKELETON_ROWS = ['first', 'second', 'third'];
	const COLUMNS = [
		'Indexer',
		'Status',
		'Avg response',
		'Last OK',
		'Priority',
		'Min seeders',
		'After download',
		'Seeding goal, whichever first'
	];

	const manager = new IndexersManager((count) =>
		toast.success('Indexers synced', {
			description: `${count} ${count === 1 ? 'indexer' : 'indexers'} from Prowlarr`
		})
	);
	trackUnsaved(manager);

	onMount(() => {
		manager.load();
	});
</script>

<div class="grid gap-8">
	<div class="-mb-5 flex flex-wrap items-center justify-between gap-3">
		<p class="type-meta">
			{#if manager.lastSyncedAt}
				{manager.syncError ? 'Last attempt' : 'Last synced'}
				<RelativeTime at={manager.lastSyncedAt} />
			{/if}
		</p>
		<div class="flex shrink-0 gap-2">
			<Button
				variant="outline"
				size="sm"
				onclick={() => manager.syncNow()}
				disabled={manager.syncing || manager.loadState === LoadState.LOADING}
			>
				<RefreshCw class={manager.syncing ? 'animate-spin' : ''} />
				Sync now
			</Button>
			<Button
				variant="outline"
				size="sm"
				href={manager.prowlarrUrl || undefined}
				target="_blank"
				rel="noopener noreferrer"
				disabled={!manager.prowlarrUrl}
			>
				Open Prowlarr
				<ExternalLink />
			</Button>
		</div>
	</div>

	{#if manager.loadError}
		<Alert.Root variant="destructive">
			<CircleAlert />
			<Alert.Title>Couldn't load indexers</Alert.Title>
			<Alert.Description>{manager.loadError}</Alert.Description>
		</Alert.Root>
	{:else if manager.syncError}
		<Alert.Root variant="destructive">
			<CircleAlert />
			<Alert.Title>Prowlarr sync failed</Alert.Title>
			<Alert.Description>
				{manager.syncError}. The list below is from the last successful sync.
			</Alert.Description>
		</Alert.Root>
	{/if}

	{#if manager.isEmpty}
		<Card.Root class="flex flex-col items-center gap-2 px-6 py-12 text-center">
			<Rss class="size-8 text-muted-foreground" />
			<p class="font-medium">Prowlarr has no indexers</p>
			<p class="max-w-sm text-sm text-muted-foreground">
				Add torrent indexers in Prowlarr, then sync. Disabled and usenet indexers aren't listed.
			</p>
		</Card.Root>
	{:else if manager.showsTable}
		<Card.Root class="min-w-0 py-0">
			<Table.Root>
				<Table.Header>
					<Table.Row>
						{#each COLUMNS as column (column)}
							<Table.Head class="whitespace-nowrap">{column}</Table.Head>
						{/each}
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#if manager.loadState === LoadState.LOADING}
						{#each SKELETON_ROWS as key (key)}
							<Table.Row>
								<Table.Cell colspan={COLUMNS.length}><Skeleton class="h-8 w-full" /></Table.Cell>
							</Table.Row>
						{/each}
					{:else}
						{#each manager.rows as row (row.indexer.id)}
							<IndexerTableRow {row} {manager} />
						{/each}
					{/if}
				</Table.Body>
			</Table.Root>
		</Card.Root>
	{/if}

	{#if manager.options}
		<SettingsGroup title="All indexers">
			<SettingRow id="sync-interval" inline label="Sync from Prowlarr every">
				<NumberField
					id="sync-interval"
					unit="min"
					min={LIMITS.SYNC_INTERVAL_MINUTES.MIN}
					max={LIMITS.SYNC_INTERVAL_MINUTES.MAX}
					bind:value={manager.options.syncIntervalMinutes}
				/>
			</SettingRow>
			<SettingRow id="search-timeout" inline label="Search timeout">
				<NumberField
					id="search-timeout"
					unit="sec"
					min={LIMITS.SEARCH_TIMEOUT_SECONDS.MIN}
					max={LIMITS.SEARCH_TIMEOUT_SECONDS.MAX}
					bind:value={manager.options.searchTimeoutSeconds}
				/>
			</SettingRow>
			<SettingRow id="result-cache" inline label="Keep results for">
				<NumberField
					id="result-cache"
					unit="min"
					min={LIMITS.RESULT_CACHE_MINUTES.MIN}
					max={LIMITS.RESULT_CACHE_MINUTES.MAX}
					bind:value={manager.options.resultCacheMinutes}
				/>
				{#snippet below()}
					{#if manager.optionsError}
						<p class="text-sm text-destructive" role="alert">{manager.optionsError}</p>
					{/if}
				{/snippet}
			</SettingRow>
		</SettingsGroup>
	{/if}
</div>
