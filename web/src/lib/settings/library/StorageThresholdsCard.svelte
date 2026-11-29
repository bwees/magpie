<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Input } from '$lib/components/ui/input';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { StorageThresholdsManager, THRESHOLD_FIELDS } from './storage-thresholds.svelte';

	const manager = new StorageThresholdsManager();

	onMount(() => {
		void manager.load();
	});
</script>

<Card.Root>
	<Card.Header>
		<Card.Title>Storage suggestions</Card.Title>
		<Card.Description>
			When the Storage page suggests deleting a movie or season. A zero turns a rule off.
		</Card.Description>
	</Card.Header>
	<Card.Content>
		{#if manager.status === LoadStatus.LOADING}
			<Skeleton class="h-32 w-full" />
		{:else if manager.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-2" role="alert">
				<span class="text-sm text-destructive">{manager.error}</span>
				<Button size="sm" variant="outline" onclick={() => manager.load()}>Retry</Button>
			</div>
		{:else}
			<form
				class="grid gap-3"
				onsubmit={(event) => {
					event.preventDefault();
					void manager.save();
				}}
			>
				{#each THRESHOLD_FIELDS as { field, label, unit } (field)}
					<div class="grid gap-1 sm:grid-cols-[14rem_1fr] sm:items-center">
						<label for="storage-{field}" class="text-sm">{label}</label>
						<div class="flex items-center gap-2">
							<Input
								id="storage-{field}"
								type="number"
								min="0"
								step="any"
								class="w-24"
								bind:value={manager.draft[field]}
							/>
							<span class="text-sm text-muted-foreground">{unit}</span>
						</div>
					</div>
				{/each}
				{#if manager.draftError}
					<span class="text-sm text-destructive" role="alert">{manager.draftError}</span>
				{/if}
				<div>
					<Button type="submit" variant="outline" disabled={manager.saving}>Save</Button>
				</div>
			</form>
		{/if}
	</Card.Content>
</Card.Root>
