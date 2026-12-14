<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Label } from '$lib/components/ui/label';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { seasonLabel } from '$lib/catalog/episodes';
	import { LoadStatus } from '$lib/load-status';
	import type { SeasonRequest } from './season-request.svelte';

	let { picker, titleName }: { picker: SeasonRequest; titleName: string } = $props();
</script>

<Dialog.Root
	open={picker.open}
	onOpenChange={(open) => {
		if (!open) picker.close();
	}}
>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>Request seasons of {titleName}</Dialog.Title>
			<Dialog.Description>
				Pick the seasons you want. Magpie already gets the monitored ones.
			</Dialog.Description>
		</Dialog.Header>
		{#if picker.status === LoadStatus.LOADING}
			<Skeleton class="h-32 w-full" />
		{:else if picker.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-2" role="alert">
				<span class="text-sm text-status-action">{picker.error}</span>
				<Button size="sm" variant="outline" onclick={() => picker.load()}>Retry</Button>
			</div>
		{:else if picker.seasons.length === 0}
			<p class="type-meta">TMDB lists no seasons for this series yet.</p>
		{:else}
			<ul class="grid max-h-72 gap-1 overflow-y-auto" aria-label="Seasons">
				{#each picker.seasons as season (season.number)}
					{@const id = `request-season-${season.number}`}
					{@const requestable = picker.isRequestable(season)}
					<li class="flex items-center gap-3 rounded-md px-1 py-1.5">
						<Checkbox
							{id}
							checked={!requestable || picker.chosen.has(season.number)}
							disabled={!requestable}
							onCheckedChange={(on) => picker.toggle(season.number, on === true)}
						/>
						<Label for={id} class="flex-1 font-normal">{seasonLabel(season.number)}</Label>
						<span class="type-meta">{picker.stateLabel(season)}</span>
					</li>
				{/each}
			</ul>
		{/if}
		<Dialog.Footer>
			<Button variant="outline" onclick={() => picker.close()}>Cancel</Button>
			<Button disabled={!picker.canSubmit} onclick={() => picker.submit()}>Request</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
