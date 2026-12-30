<script lang="ts">
	import { onMount } from 'svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Select from '$lib/components/ui/select';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import { AccountMerge } from './account-merge.svelte';
	import { getSession } from './session.svelte';

	const ROW_ID = 'jellyfin-account';

	const account = new AccountMerge(getSession());
	const name = $derived(account.selected?.displayName ?? '');

	onMount(() => {
		if (!account.mergedName) account.load();
	});
</script>

<SettingRow id={ROW_ID} label="Jellyfin account">
	{#if account.mergedName}
		<span id={ROW_ID} class="text-sm">{account.mergedName}</span>
	{:else}
		<div class="flex gap-2">
			<Select.Root type="single" bind:value={account.selectedId}>
				<Select.Trigger id={ROW_ID} class="w-44">{name || 'Select a user'}</Select.Trigger>
				<Select.Content>
					{#each account.users as user (user.id)}
						<Select.Item value={user.id} label={user.displayName} />
					{/each}
				</Select.Content>
			</Select.Root>
			<Button
				variant="outline"
				disabled={!account.selected}
				onclick={() => (account.confirming = true)}
			>
				Merge
			</Button>
		</div>
	{/if}
</SettingRow>

<ConfirmDialog
	open={account.confirming}
	title="Merge with {name}?"
	effect="{name} becomes the local admin and keeps the titles, requests and API keys of both accounts. You cannot undo this."
	confirmLabel="Merge accounts"
	busy={account.merging}
	onConfirm={() => account.merge()}
	onCancel={() => (account.confirming = false)}
/>
