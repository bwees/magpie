<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import type { RequestsPage } from './requests-page.svelte';

	let { page }: { page: RequestsPage } = $props();

	const declineBusy = $derived(page.declining ? page.busy.has(page.declining.id) : false);
	const removeBusy = $derived(page.removing ? page.busy.has(page.removing.id) : false);
</script>

<ConfirmDialog
	open={page.removing !== undefined}
	title="Remove {page.removing ? page.titleOf(page.removing) : 'this title'} from your library?"
	effect="Your requests for it go too. When nobody else has the title, Magpie deletes its files."
	confirmLabel="Remove from my library"
	busy={removeBusy}
	onConfirm={() => page.removeFromLibrary()}
	onCancel={() => (page.removing = undefined)}
/>

<Dialog.Root
	open={page.declining !== undefined}
	onOpenChange={(open) => {
		if (!open) page.declining = undefined;
	}}
>
	<Dialog.Content class="sm:max-w-md">
		{#if page.declining}
			<Dialog.Header>
				<Dialog.Title>Decline {page.titleOf(page.declining)}?</Dialog.Title>
				<Dialog.Description>
					{page.declining.requester.displayName || 'The requester'} sees the reason, if you give one.
				</Dialog.Description>
			</Dialog.Header>
			<div class="grid gap-2">
				<Label for="decline-reason">Reason (optional)</Label>
				<Input
					id="decline-reason"
					bind:value={page.declineReason}
					placeholder="Already on another server"
				/>
			</div>
			<Dialog.Footer>
				<Button variant="outline" onclick={() => (page.declining = undefined)}>Cancel</Button>
				<Button variant="destructive" disabled={declineBusy} onclick={() => page.decline()}>
					Decline
				</Button>
			</Dialog.Footer>
		{/if}
	</Dialog.Content>
</Dialog.Root>
