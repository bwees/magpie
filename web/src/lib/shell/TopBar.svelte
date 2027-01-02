<script lang="ts">
	import { page } from '$app/state';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import SearchOverlay from '$lib/catalog/SearchOverlay.svelte';
	import TopSearch from '$lib/catalog/TopSearch.svelte';
	import { getLive, LiveStatus } from '$lib/live/live-client.svelte';
	import NotificationBell from '$lib/notifications/NotificationBell.svelte';
	import ScopePickerDialog from '$lib/requests/ScopePickerDialog.svelte';
	import { getSession } from '$lib/session/session.svelte';
	import AvatarMenu from './AvatarMenu.svelte';
	import { getShell } from './shell-state.svelte';

	const RECONNECTING = 'Reconnecting…';

	const shell = getShell();
	const session = getSession();
	const live = getLive();
	const back = $derived(shell.backFrom(page.url.pathname));
	const search = shell.search;
	const requests = shell.searchRequests;
	const actionLabel = $derived(session.isAdmin ? 'Add' : 'Request');
	const placeholder = $derived(shell.searchPlaceholder(session.navRole));
</script>

<header class="sticky top-0 z-30 border-b bg-background/80 backdrop-blur">
	<div
		class="grid h-14 grid-cols-[1fr_auto] items-center gap-3 px-4 md:grid-cols-[1fr_minmax(0,28rem)_1fr] md:gap-4 md:px-6"
	>
		<div class="flex min-w-0 items-center">
			{#if back}
				<a
					href={back.href}
					onclick={(event) => {
						if (!shell.trail.previous || event.metaKey || event.ctrlKey) return;
						event.preventDefault();
						history.back();
					}}
					class="flex items-center gap-1 truncate text-sm text-muted-foreground hover:text-foreground"
				>
					<ChevronLeft class="size-4 shrink-0" aria-hidden="true" />
					{back.label}
				</a>
			{/if}
		</div>

		{#if !shell.isMobile}
			<TopSearch {search} {requests} {actionLabel} {placeholder} />
		{/if}

		<div class="flex items-center justify-end gap-1 md:gap-3">
			{#if live.status === LiveStatus.RECONNECTING}
				<span
					class="flex items-center gap-1.5 text-xs text-muted-foreground"
					role="status"
					aria-live="polite"
				>
					<LoaderCircle
						class="size-3.5 animate-spin motion-reduce:animate-none"
						aria-hidden="true"
					/>
					<span class="sr-only sm:not-sr-only">{RECONNECTING}</span>
				</span>
			{/if}
			{#if shell.isMobile}
				<SearchOverlay {search} {requests} {actionLabel} {placeholder} />
			{/if}
			<ScopePickerDialog {requests} {actionLabel} />

			<NotificationBell />

			<AvatarMenu />
		</div>
	</div>
</header>
