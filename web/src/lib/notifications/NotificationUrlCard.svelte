<script lang="ts">
	import Send from '@lucide/svelte/icons/send';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as Card from '$lib/components/ui/card';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { cn } from '$lib/utils';
	import {
		TestOutcome,
		type NotificationSettings,
		type NotificationUrlCard
	} from './notification-settings.svelte';

	let { card, settings }: { card: NotificationUrlCard; settings: NotificationSettings } = $props();

	const ENTER = 'Enter';
	const labelId = $derived(`notification-label-${card.url.id}`);
	const count = $derived(settings.eventCount(card));
	const noEvents = $derived(count.chosen === 0);
</script>

<Card.Root>
	<Card.Header>
		<Card.Title class="flex min-w-0 flex-wrap items-center gap-2">
			<Label for={labelId} class="sr-only">Label</Label>
			<Input
				id={labelId}
				bind:value={card.label}
				disabled={card.busy}
				class="h-8 max-w-64 font-medium"
				onblur={() => settings.saveLabel(card)}
				onkeydown={(event) => {
					if (event.key === ENTER) settings.saveLabel(card);
				}}
			/>
			<Badge
				variant="outline"
				class={cn(
					'border-transparent',
					TONE_SOFT[noEvents ? StatusTone.WAITING : StatusTone.INFO]
				)}
			>
				{noEvents ? 'No events' : `${count.chosen} of ${count.total} events`}
			</Badge>
		</Card.Title>
		<Card.Description class="grid gap-1">
			<code class="truncate font-mono text-xs">{card.url.maskedUrl}</code>
			{#if card.url.lastError}
				<span class="text-xs break-words text-destructive"
					>Last send failed: {card.url.lastError}</span
				>
			{:else if card.url.lastSentAt}
				<span class="text-xs">Last sent <RelativeTime at={card.url.lastSentAt} /></span>
			{/if}
		</Card.Description>
		<Card.Action class="flex gap-1">
			<Button size="sm" variant="outline" disabled={card.busy} onclick={() => settings.test(card)}>
				<Send />
				{card.testing ? 'Sending…' : 'Send test'}
			</Button>
			<Button
				size="sm"
				variant="ghost"
				class="text-destructive hover:text-destructive"
				disabled={card.busy}
				onclick={() => settings.askRemove(card)}
			>
				Delete
			</Button>
		</Card.Action>
	</Card.Header>
	<Card.Content class="grid gap-4">
		{#if noEvents}
			<p class={cn('rounded-lg px-3 py-2 text-sm', TONE_SOFT[StatusTone.WAITING])} role="status">
				This URL gets no events. Tick the events it should get.
			</p>
		{:else if card.added}
			<p class={cn('rounded-lg px-3 py-2 text-sm', TONE_SOFT[StatusTone.PROCESSING])}>
				This URL starts with the {count.chosen} events below. Send a test to check that it works.
			</p>
		{/if}
		{#if card.testOutcome}
			<p
				role="status"
				class={cn(
					'text-sm break-words',
					card.testOutcome === TestOutcome.FAILED ? 'text-destructive' : 'text-muted-foreground'
				)}
			>
				{card.testMessage}
			</p>
		{/if}
		{#each settings.groups as group (group.label)}
			<fieldset class="grid gap-2">
				<legend class="mb-2 text-xs font-medium text-muted-foreground">
					{group.label} · {card.chosenIn(group)} of {group.kinds.length}
				</legend>
				<div class="grid gap-2 sm:grid-cols-2">
					{#each group.kinds as kind (kind.kind)}
						{@const id = `${card.url.id}-${kind.kind}`}
						<div class="flex items-center gap-2">
							<Checkbox
								{id}
								checked={card.subscribes(kind.kind)}
								disabled={card.saving}
								onCheckedChange={(checked) => settings.setKind(card, kind.kind, checked)}
							/>
							<Label for={id} class="text-sm font-normal">{kind.label}</Label>
						</div>
					{/each}
				</div>
			</fieldset>
		{/each}
		{#if card.error}
			<p class="text-sm break-words text-destructive" role="alert">{card.error}</p>
		{/if}
	</Card.Content>
</Card.Root>
