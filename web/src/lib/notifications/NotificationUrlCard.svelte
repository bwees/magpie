<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Radio from '@lucide/svelte/icons/radio';
	import Send from '@lucide/svelte/icons/send';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { cn } from '$lib/utils';
	import {
		SendResult,
		TestOutcome,
		type NotificationSettings,
		type NotificationUrlCard
	} from './notification-settings.svelte';

	let { card, settings }: { card: NotificationUrlCard; settings: NotificationSettings } = $props();

	const ENTER = 'Enter';
	const labelId = $derived(`notification-label-${card.url.id}`);
	const formId = $derived(`notification-form-${card.url.id}`);
	const name = $derived(card.url.label || card.service);
	const open = $derived(settings.editing === card);
	const summary = $derived(settings.eventSummary(card));
	const count = $derived(settings.eventCount(card));
</script>

<li>
	<div
		class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-2 px-3 py-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_minmax(0,0.8fr)_auto] sm:gap-x-4 sm:px-4"
	>
		<div class="col-start-1 row-start-1 flex min-w-0 items-center gap-2.5">
			<div
				class="grid size-8 shrink-0 place-items-center rounded-lg border bg-muted/50 text-muted-foreground"
				aria-hidden="true"
			>
				<Radio class="size-4" />
			</div>
			<div class="min-w-0">
				<h3 class="type-row truncate">{name}</h3>
				<p class="type-meta">{card.service}</p>
			</div>
		</div>
		<div
			class="col-span-2 col-start-1 row-start-2 min-w-0 sm:col-span-1 sm:col-start-2 sm:row-start-1"
		>
			{#if summary.count === 0}
				<Badge variant="secondary" class={TONE_SOFT[StatusTone.WAITING]}>No events</Badge>
			{:else}
				<Badge variant="secondary" class="tabular-nums">
					{summary.count}
					{summary.count === 1 ? 'event' : 'events'}
				</Badge>
				<p class="type-meta mt-0.5 truncate" title={summary.names}>{summary.names}</p>
			{/if}
		</div>
		<div
			class="col-span-2 col-start-1 row-start-3 text-sm sm:col-span-1 sm:col-start-3 sm:row-start-1"
		>
			{#if card.sendResult === SendResult.FAILED}
				<span class={cn('font-medium', TONE_TEXT[StatusTone.ACTION])}>Send failed</span>
			{:else if card.sendResult === SendResult.SENT && card.url.lastSentAt}
				<span class={cn('font-medium', TONE_TEXT[StatusTone.DONE])}>Sent</span>
				<RelativeTime at={card.url.lastSentAt} class="type-meta block" />
			{:else}
				<span class="type-meta">No sends yet</span>
			{/if}
		</div>
		<Button
			variant="outline"
			size="sm"
			class="col-start-2 row-start-1 sm:col-start-4"
			aria-expanded={open}
			aria-controls={formId}
			aria-label="Edit {name}"
			onclick={() => settings.edit(card)}
		>
			Edit
			<ChevronDown class={cn('transition-transform', open && 'rotate-180')} />
		</Button>
	</div>

	{#if open}
		<div id={formId} class="grid gap-4 border-t bg-muted/25 px-3 py-4 sm:px-4">
			<div class="grid gap-1.5">
				<Label for={labelId}>Label</Label>
				<Input
					id={labelId}
					bind:value={card.label}
					disabled={card.busy}
					class="h-8 max-w-64"
					onblur={() => settings.saveLabel(card)}
					onkeydown={(event) => {
						if (event.key === ENTER) settings.saveLabel(card);
					}}
				/>
				<code class="truncate font-mono text-xs text-muted-foreground">{card.url.maskedUrl}</code>
				{#if card.url.lastError}
					<p class={cn('text-sm break-words', TONE_TEXT[StatusTone.ACTION])}>
						Last send failed: {card.url.lastError}
					</p>
				{/if}
			</div>
			{#if count.chosen === 0}
				<p class={cn('rounded-lg px-3 py-2 text-sm', TONE_SOFT[StatusTone.WAITING])} role="status">
					This URL gets no events. Tick the events it should get.
				</p>
			{:else if card.added}
				<p class={cn('rounded-lg px-3 py-2 text-sm', TONE_SOFT[StatusTone.PROCESSING])}>
					This URL starts with the {count.chosen} of {count.total} events below. Send a test to check
					that it works.
				</p>
			{/if}
			{#if card.testOutcome}
				<p
					role="status"
					class={cn(
						'text-sm break-words',
						card.testOutcome === TestOutcome.FAILED
							? TONE_TEXT[StatusTone.ACTION]
							: 'text-muted-foreground'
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
				<p class={cn('text-sm break-words', TONE_TEXT[StatusTone.ACTION])} role="alert">
					{card.error}
				</p>
			{/if}
			<div class="flex flex-wrap items-center justify-between gap-2 border-t pt-3">
				<Button
					variant="destructive"
					size="sm"
					disabled={card.busy}
					onclick={() => settings.askRemove(card)}
				>
					<Trash2 />
					Delete destination
				</Button>
				<Button
					variant="outline"
					size="sm"
					disabled={card.busy}
					onclick={() => settings.test(card)}
				>
					<Send />
					{card.testing ? 'Sending…' : 'Send test'}
				</Button>
			</div>
		</div>
	{/if}
</li>
