<script lang="ts">
	import * as AlertDialog from '$lib/components/ui/alert-dialog';
	import { cn } from '$lib/utils';
	import type { StorageManager } from './storage-manager.svelte';
	import { formatSize } from '$lib/format';
	import { DeleteMode, isSeries, seasonsSummary } from './storage';

	let { manager }: { manager: StorageManager } = $props();

	const MODES = [
		{
			mode: DeleteMode.STOP_MONITORING,
			label: 'Delete files, stop monitoring',
			hint: 'Titles stay in Magpie. What you delete won’t be downloaded again.'
		},
		{
			mode: DeleteMode.REMOVE_TITLES,
			label: 'Remove titles & delete their files',
			hint: 'Only when every selected title is selected whole.'
		}
	];

	const summary = $derived(
		manager.selectedTitles
			.map(({ title, units }) =>
				isSeries(title) ? `${title.name} ${seasonsSummary(units)}` : title.name
			)
			.join(', ')
	);
	const stopsMonitoring = $derived(
		manager.deleteMode === DeleteMode.STOP_MONITORING || !manager.wholeTitlesSelected
	);
	const fileCount = $derived(
		manager.selectedUnits.reduce((total, unit) => total + unit.group.files.length, 0)
	);
</script>

<AlertDialog.Root
	open={manager.confirming}
	onOpenChange={(open) => {
		if (!open) manager.cancelDelete();
	}}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Delete {formatSize(manager.selectedBytes)}?</AlertDialog.Title>
			<AlertDialog.Description>
				{fileCount}
				{fileCount === 1 ? 'file' : 'files'} from {summary}. This can’t be undone.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<div class="grid gap-2" role="radiogroup" aria-label="How to delete">
			{#each MODES as option (option.mode)}
				{@const disabled = option.mode === DeleteMode.REMOVE_TITLES && !manager.wholeTitlesSelected}
				<label
					class={cn(
						'flex cursor-pointer gap-3 rounded-lg border p-3 text-sm',
						manager.deleteMode === option.mode && !disabled && 'border-primary bg-primary/5',
						disabled && 'cursor-not-allowed opacity-50'
					)}
				>
					<input
						type="radio"
						class="mt-0.5 accent-primary"
						name="storage-delete-mode"
						value={option.mode}
						{disabled}
						checked={manager.deleteMode === option.mode && !disabled}
						onchange={() => (manager.deleteMode = option.mode)}
					/>
					<span class="grid gap-0.5">
						<span class="font-medium">{option.label}</span>
						<span class="text-xs text-muted-foreground">{option.hint}</span>
					</span>
				</label>
			{/each}
		</div>
		{#if manager.seriesSelected && stopsMonitoring}
			<label class="flex cursor-pointer gap-3 rounded-lg border p-3 text-sm">
				<input
					type="checkbox"
					class="mt-0.5 accent-primary"
					bind:checked={manager.stopWholeSeries}
				/>
				<span class="grid gap-0.5">
					<span class="font-medium">Stop monitoring the whole series</span>
					<span class="text-xs text-muted-foreground">
						Also stops seasons that have no files yet and seasons that come later. Off: only the
						selected seasons stop.
					</span>
				</span>
			</label>
		{/if}
		<AlertDialog.Footer>
			<AlertDialog.Cancel disabled={manager.deleting}>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class="bg-destructive text-white hover:bg-destructive/90"
				disabled={manager.deleting}
				onclick={() => manager.confirmDelete()}
			>
				Delete {formatSize(manager.selectedBytes)}
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
