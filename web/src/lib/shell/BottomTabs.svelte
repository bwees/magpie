<script lang="ts">
	import { page } from '$app/state';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import {
		bottomTabsFor,
		isActionTab,
		moreTabItemsFor,
		ownsPath,
		type BottomTab
	} from '$lib/navigation/nav';
	import { getSession } from '$lib/session/session.svelte';
	import { cn } from '$lib/utils';
	import NavBadge from './NavBadge.svelte';
	import { getShell } from './shell-state.svelte';

	const shell = getShell();
	const session = getSession();
	const tabs = $derived(bottomTabsFor(session.navRole));
	const more = $derived(moreTabItemsFor(session.navRole));
	const moreActive = $derived(more.some((item) => ownsPath(item, page.url.pathname)));

	const tabClass =
		'relative flex h-14 min-w-0 flex-1 flex-col items-center justify-center gap-0.5 text-[10px]';
</script>

{#snippet tabContent(tab: BottomTab, badge: number)}
	<tab.icon class="size-5" />
	<span class="truncate">{tab.label}</span>
	{#if badge && !isActionTab(tab) && tab.badge}
		<NavBadge
			source={tab.badge}
			count={badge}
			label={shell.badgeLabel(tab)}
			class="absolute top-1.5 left-1/2 ml-1.5"
		/>
	{/if}
{/snippet}

<nav
	aria-label="Main"
	class="fixed inset-x-0 bottom-0 z-40 flex border-t bg-background/90 pb-[env(safe-area-inset-bottom)] backdrop-blur"
>
	{#each tabs as tab (tab.label)}
		{#if isActionTab(tab)}
			<button
				type="button"
				class={cn(tabClass, 'text-muted-foreground')}
				onclick={() => shell.run(tab.action)}
			>
				{@render tabContent(tab, 0)}
			</button>
		{:else}
			{@const active = ownsPath(tab, page.url.pathname)}
			<a
				href={tab.route}
				aria-current={active ? 'page' : undefined}
				class={cn(tabClass, active ? 'text-primary' : 'text-muted-foreground')}
			>
				{@render tabContent(tab, shell.badgeFor(tab))}
			</a>
		{/if}
	{/each}
	{#if more.length > 0}
		<DropdownMenu.Root>
			<DropdownMenu.Trigger
				class={cn(tabClass, moreActive ? 'text-primary' : 'text-muted-foreground')}
			>
				<Ellipsis class="size-5" />
				<span>More</span>
			</DropdownMenu.Trigger>
			<DropdownMenu.Content side="top" align="end" class="w-44">
				{#each more as item (item.route)}
					<DropdownMenu.Item>
						{#snippet child({ props })}
							<a href={item.route} {...props}>
								<item.icon />
								{item.label}
							</a>
						{/snippet}
					</DropdownMenu.Item>
				{/each}
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	{/if}
</nav>
