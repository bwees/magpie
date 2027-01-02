<script lang="ts">
	import { onMount } from 'svelte';
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import * as Alert from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { Switch } from '$lib/components/ui/switch';
	import * as Table from '$lib/components/ui/table';
	import { LoadStatus } from '$lib/load-status';
	import SettingRow from '$lib/settings/ui/SettingRow.svelte';
	import SettingsGroup from '$lib/settings/ui/SettingsGroup.svelte';
	import UserCard from './UserCard.svelte';
	import UserTableRow from './UserTableRow.svelte';
	import { PERMISSION_TOGGLES, USER_TABLE_COLUMNS, UsersManager } from './users-manager.svelte';

	let { selfId }: { selfId: string } = $props();

	const SKELETON_ROWS = ['first', 'second', 'third'];

	// svelte-ignore state_referenced_locally
	const manager = new UsersManager(selfId);

	onMount(() => {
		manager.load();
	});
</script>

<div class="grid gap-8">
	{#if manager.status === LoadStatus.ERROR}
		<Alert.Root variant="destructive">
			<CircleAlert />
			<Alert.Title>Could not load users</Alert.Title>
			<Alert.Description>
				<p>{manager.loadError}</p>
				<Button variant="outline" size="sm" class="mt-2" onclick={() => manager.load()}>
					Retry
				</Button>
			</Alert.Description>
		</Alert.Root>
	{:else}
		<SettingsGroup>
			<div class="@container px-4 py-4 sm:px-5">
				{#if manager.status === LoadStatus.LOADING}
					<div class="grid gap-3" role="status" aria-label="Loading users">
						{#each SKELETON_ROWS as key (key)}
							<Skeleton class="h-10 w-full" />
						{/each}
					</div>
				{:else}
					<div class="hidden @2xl:block">
						<Table.Root>
							<Table.Header>
								<Table.Row>
									{#each USER_TABLE_COLUMNS as column (column.label)}
										<Table.Head
											class={column.isSwitch
												? 'w-20 text-center text-xs leading-tight whitespace-normal'
												: undefined}
										>
											{column.label}
										</Table.Head>
									{/each}
								</Table.Row>
							</Table.Header>
							<Table.Body>
								{#each manager.rows as row (row.user.id)}
									<UserTableRow {row} {manager} />
								{/each}
							</Table.Body>
						</Table.Root>
					</div>
					<div class="flex min-w-0 flex-col gap-3 @2xl:hidden">
						{#each manager.rows as row (row.user.id)}
							<UserCard {row} {manager} />
						{/each}
					</div>
				{/if}
			</div>
		</SettingsGroup>

		<SettingsGroup
			id="user-defaults"
			title="Defaults for new users"
			description="Jellyfin users get these permissions the first time they sign in."
		>
			{#if manager.defaults}
				{#each PERMISSION_TOGGLES as toggle (toggle.key)}
					<SettingRow id="default-{toggle.key}" label={toggle.label} inline>
						<Switch
							id="default-{toggle.key}"
							checked={manager.defaults[toggle.key]}
							onCheckedChange={(value) => manager.setDefault(toggle.key, value)}
						/>
					</SettingRow>
				{/each}
				{#if manager.defaultsError}
					<p class="px-4 py-3 text-sm text-destructive sm:px-5" role="alert">
						{manager.defaultsError}
					</p>
				{/if}
			{:else}
				<Skeleton class="h-24 w-full" />
			{/if}
		</SettingsGroup>

		<SettingsGroup title="Sign-in">
			<SettingRow
				id="allow-jellyfin"
				label="Allow Jellyfin sign-in"
				help="The local admin can always sign in."
				inline
			>
				<Switch
					id="allow-jellyfin"
					bind:checked={() => manager.allowJellyfin, (value) => manager.requestAllowJellyfin(value)}
					disabled={manager.status !== LoadStatus.READY}
				/>
				{#snippet below()}
					{#if manager.signInError}
						<p class="text-sm text-destructive" role="alert">{manager.signInError}</p>
					{/if}
				{/snippet}
			</SettingRow>
		</SettingsGroup>
	{/if}
</div>

<ConfirmDialog
	open={manager.pending !== undefined}
	title={manager.pending?.title ?? ''}
	effect={manager.pending?.effect ?? ''}
	confirmLabel={manager.pending?.confirmLabel ?? ''}
	onConfirm={() => manager.confirmPending()}
	onCancel={() => manager.cancelPending()}
/>
