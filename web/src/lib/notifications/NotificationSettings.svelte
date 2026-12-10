<script lang="ts">
	import { onMount } from 'svelte';
	import CircleAlert from '@lucide/svelte/icons/circle-alert';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import * as Alert from '$lib/components/ui/alert';
	import Plus from '@lucide/svelte/icons/plus';
	import EmptyState from '$lib/components/EmptyState.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { LoadStatus } from '$lib/load-status';
	import { NotificationSettings } from './notification-settings.svelte';
	import NotificationUrlCard from './NotificationUrlCard.svelte';
	import {
		EXAMPLE_SCHEMES,
		MAX_NOTIFICATION_URLS,
		SDK_NOTIFICATIONS,
		SHOUTRRR_DOCS_URL
	} from './notification-source';

	let { admin }: { admin: boolean } = $props();

	// svelte-ignore state_referenced_locally
	const settings = new NotificationSettings(SDK_NOTIFICATIONS, admin);

	onMount(() => {
		settings.load();
	});

	const pending = $derived(settings.pendingRemove);
	const pendingEvents = $derived.by(() => {
		if (!pending) return '';
		const { chosen } = settings.eventSummary(pending);
		return `${chosen} ${chosen === 1 ? 'event' : 'events'}`;
	});
</script>

<div class="grid gap-4">
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div class="min-w-0">
			<h2 class="type-section">Destinations</h2>
			<p class="type-meta mt-1">
				Send selected events to other services. The bell still shows your notifications.
			</p>
		</div>
		{#if settings.status === LoadStatus.READY}
			<Button
				size="sm"
				aria-expanded={settings.addOpen}
				disabled={settings.atLimit}
				onclick={() => settings.toggleAdd()}
			>
				<Plus />
				Add destination
			</Button>
		{/if}
	</div>

	{#if settings.status === LoadStatus.ERROR}
		<Alert.Root variant="destructive">
			<CircleAlert />
			<Alert.Title>Could not load notification settings</Alert.Title>
			<Alert.Description>
				<p>{settings.loadError}</p>
				<Button variant="outline" size="sm" class="mt-2" onclick={() => settings.load()}>
					Retry
				</Button>
			</Alert.Description>
		</Alert.Root>
	{:else if settings.status === LoadStatus.LOADING}
		<div class="grid gap-3" role="status" aria-label="Loading notification settings">
			<Skeleton class="h-40 w-full" />
			<Skeleton class="h-24 w-full" />
		</div>
	{:else}
		{#if settings.addOpen}
			<Card.Root>
				<Card.Header>
					<Card.Title>Add a destination</Card.Title>
					<Card.Description>
						Paste a <a
							class="underline underline-offset-2 hover:text-foreground"
							href={SHOUTRRR_DOCS_URL}
							target="_blank"
							rel="noreferrer">shoutrrr</a
						>
						URL. Up to {MAX_NOTIFICATION_URLS} per account.
					</Card.Description>
				</Card.Header>
				<Card.Content>
					<form
						class="grid gap-3"
						onsubmit={(event) => {
							event.preventDefault();
							settings.add();
						}}
					>
						<div class="grid gap-3 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)]">
							<div class="grid gap-1.5">
								<Label for="notification-new-label">Label</Label>
								<Input
									id="notification-new-label"
									bind:value={settings.newLabel}
									placeholder="Phone"
									disabled={settings.adding || settings.atLimit}
								/>
							</div>
							<div class="grid gap-1.5">
								<Label for="notification-new-url">URL</Label>
								<Input
									id="notification-new-url"
									bind:value={settings.newUrl}
									placeholder="discord://token@webhook-id"
									autocomplete="off"
									spellcheck={false}
									aria-invalid={settings.addError ? true : undefined}
									aria-describedby="notification-new-url-help"
									disabled={settings.adding || settings.atLimit}
								/>
							</div>
						</div>
						<div id="notification-new-url-help" class="flex flex-wrap items-center gap-1.5">
							<span class="text-xs text-muted-foreground">For example</span>
							{#each EXAMPLE_SCHEMES as scheme (scheme)}
								<button
									type="button"
									class="rounded-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
									onclick={() => settings.useScheme(scheme)}
								>
									<Badge variant="secondary" class="font-mono">{scheme}</Badge>
								</button>
							{/each}
						</div>
						{#if settings.addError}
							<p class="text-sm break-words text-destructive" role="alert">{settings.addError}</p>
						{/if}
						<div class="flex justify-end">
							<Button
								type="submit"
								disabled={settings.adding || settings.atLimit || settings.newUrl.trim() === ''}
							>
								{settings.adding ? 'Adding…' : 'Add destination'}
							</Button>
						</div>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}

		{#if settings.cards.length === 0}
			<EmptyState>No destinations yet. Add one to get notifications on another service.</EmptyState>
		{:else}
			<ul class="divide-y overflow-hidden rounded-xl border bg-card" aria-label="Destinations">
				{#each settings.cards as card (card.url.id)}
					<NotificationUrlCard {card} {settings} />
				{/each}
			</ul>
		{/if}
		{#if settings.atLimit}
			<p class="type-meta">
				You have {MAX_NOTIFICATION_URLS} destinations. Delete one to add another.
			</p>
		{/if}
	{/if}
</div>

<ConfirmDialog
	open={pending !== undefined}
	title="Delete {pending?.url.label || pending?.service}?"
	effect="Magpie stops sending {pendingEvents} to this destination and forgets the stored URL. To get them again, paste the full URL again."
	confirmLabel="Delete destination"
	busy={pending?.saving ?? false}
	onConfirm={() => settings.confirmRemove()}
	onCancel={() => settings.cancelRemove()}
/>
