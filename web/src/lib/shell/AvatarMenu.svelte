<script lang="ts">
	import Bell from '@lucide/svelte/icons/bell';
	import User from '@lucide/svelte/icons/user';
	import LogOut from '@lucide/svelte/icons/log-out';
	import Info from '@lucide/svelte/icons/info';
	import * as Avatar from '$lib/components/ui/avatar';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import {
		NOTIFICATION_SETTINGS_PATH,
		ROLE_LABELS,
		Route,
		initials,
		phoneMenuItemsFor
	} from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import { getShell } from './shell-state.svelte';

	const shell = getShell();
	const session = getSession();
	const name = $derived(session.user?.displayName ?? '');
	const letters = $derived(initials(name));
	const role = $derived(ROLE_LABELS[session.navRole]);
	const pages = $derived(shell.isMobile ? phoneMenuItemsFor(session.navRole) : []);
	const triggerLabel = $derived(name ? `Account menu for ${name}, ${role}` : 'Account menu');
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger class="rounded-full" aria-label={triggerLabel} title={triggerLabel}>
		<Avatar.Root class="size-8">
			<Avatar.Fallback class="bg-primary text-xs font-semibold text-primary-foreground">
				{#if letters}
					{letters}
				{:else}
					<User class="size-4" />
				{/if}
			</Avatar.Fallback>
		</Avatar.Root>
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-52">
		{#if session.user}
			<DropdownMenu.Label class="flex flex-col">
				<span class="truncate">{name}</span>
				<span class="type-meta font-normal">{role}</span>
			</DropdownMenu.Label>
			<DropdownMenu.Separator />
		{/if}
		{#if !session.isAdmin}
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a href={NOTIFICATION_SETTINGS_PATH} {...props}>
						<Bell />
						Notifications
					</a>
				{/snippet}
			</DropdownMenu.Item>
			<DropdownMenu.Separator />
		{:else if pages.length > 0}
			{#each pages as item (item.route)}
				<DropdownMenu.Item>
					{#snippet child({ props })}
						<a href={item.route} {...props}>
							<item.icon />
							{item.label}
						</a>
					{/snippet}
				</DropdownMenu.Item>
			{/each}
			<DropdownMenu.Separator />
		{/if}
		<DropdownMenu.Item>
			{#snippet child({ props })}
				<a href={Route.ABOUT} {...props}>
					<Info />
					About
				</a>
			{/snippet}
		</DropdownMenu.Item>
		<DropdownMenu.Separator />
		<DropdownMenu.Item onclick={() => session.signOut()}>
			<LogOut />
			Sign out
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
