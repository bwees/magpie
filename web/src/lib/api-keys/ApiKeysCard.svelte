<script lang="ts">
	import { onMount } from 'svelte';
	import Copy from '@lucide/svelte/icons/copy';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { ApiKeysManager } from './api-keys-manager.svelte';

	const MAX_NAME_LENGTH = 100;

	const manager = new ApiKeysManager();

	onMount(() => {
		manager.load();
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		manager.create();
	}
</script>

<Card.Root>
	<Card.Header>
		<Card.Title>API keys</Card.Title>
		<Card.Action>
			<Button
				size="sm"
				variant="outline"
				disabled={manager.status !== LoadStatus.READY}
				onclick={() => manager.openDialog()}
			>
				New key
			</Button>
		</Card.Action>
	</Card.Header>
	<Card.Content>
		{#if manager.status === LoadStatus.LOADING}
			<Skeleton class="h-10 w-full" />
		{:else if manager.status === LoadStatus.ERROR}
			<div class="flex flex-wrap items-center gap-3">
				<p class="text-sm text-destructive">{manager.error}</p>
				<Button size="sm" variant="outline" onclick={() => manager.load()}>Retry</Button>
			</div>
		{:else if manager.keys.length === 0}
			<p class="text-sm text-muted-foreground">No API keys yet.</p>
		{:else}
			<ul class="divide-y rounded-lg border text-sm">
				{#each manager.keys as key (key.id)}
					<li class="flex items-center gap-3 px-3 py-2">
						<span class="min-w-0 flex-1">
							<span class="block truncate">{key.name}</span>
							<span class="block truncate text-xs text-muted-foreground">
								{key.owner} · <RelativeTime at={key.createdAt} />
							</span>
						</span>
						<Button
							size="sm"
							variant="ghost"
							aria-label={`Delete ${key.name}`}
							onclick={() => (manager.confirming = key)}
						>
							Delete
						</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</Card.Content>
</Card.Root>

<Dialog.Root bind:open={() => manager.dialogOpen, (open) => manager.setDialogOpen(open)}>
	<Dialog.Content>
		{#if manager.created}
			<Dialog.Header>
				<Dialog.Title>{manager.name.trim()}</Dialog.Title>
				<Dialog.Description>Copy the key now. Magpie does not show it again.</Dialog.Description>
			</Dialog.Header>
			<div class="flex items-center gap-2">
				<code class="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">
					{manager.created}
				</code>
				<Button variant="outline" size="sm" onclick={() => manager.copy()}>
					<Copy />
					Copy
				</Button>
			</div>
			<Dialog.Footer>
				<Button onclick={() => manager.setDialogOpen(false)}>Done</Button>
			</Dialog.Footer>
		{:else}
			<Dialog.Header>
				<Dialog.Title>New API key</Dialog.Title>
			</Dialog.Header>
			<form class="grid gap-4" onsubmit={submit}>
				<div class="grid gap-1.5">
					<Label for="api-key-name">Name</Label>
					<Input
						id="api-key-name"
						autocomplete="off"
						maxlength={MAX_NAME_LENGTH}
						readonly={manager.saving}
						bind:value={manager.name}
					/>
				</div>
				<Dialog.Footer>
					<Button type="submit" disabled={!manager.canCreate}>Create</Button>
				</Dialog.Footer>
			</form>
		{/if}
	</Dialog.Content>
</Dialog.Root>

<ConfirmDialog
	open={manager.confirming !== undefined}
	title={`Delete ${manager.confirming?.name ?? 'key'}?`}
	effect="Apps with this key lose access at once."
	confirmLabel="Delete"
	onConfirm={() => manager.deleteConfirmed()}
	onCancel={() => (manager.confirming = undefined)}
/>
