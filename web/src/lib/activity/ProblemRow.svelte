<script lang="ts">
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import type { AttentionItemResponse } from '$lib/sdk';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu';
	import { StatusTone, TONE_SOFT } from '$lib/components/status';
	import { formatAge, formatFullDate } from '$lib/format';
	import { cn } from '$lib/utils';
	import { SNOOZE_LABELS, SnoozeLength, needsYou } from './attention';
	import { DEFAULT_KIND_ICON, KIND_ICONS } from './attention-icons';
	import type { ProblemsInbox } from './problems-inbox.svelte';

	let { item, inbox }: { item: AttentionItemResponse; inbox: ProblemsInbox } = $props();

	const subject = $derived(inbox.subject(item));
	const subjectHref = $derived(inbox.subjectHref(item));
	const button = $derived(inbox.button(item));
	const busy = $derived(inbox.busy.has(item.id));
	const tone = $derived(needsYou(item) ? StatusTone.ACTION : StatusTone.WAITING);
	const Icon = $derived(KIND_ICONS[item.kind] ?? DEFAULT_KIND_ICON);
	const menuLabel = $derived(`More for ${subject}`);
</script>

{#snippet action(className: string)}
	{#if button.href}
		<Button size="sm" variant="outline" href={button.href} class={className}>{button.label}</Button>
	{:else}
		<Button
			size="sm"
			variant={button.primary ? 'default' : 'outline'}
			class={className}
			disabled={busy}
			onclick={() => button.run?.()}
		>
			{button.label}
		</Button>
	{/if}
{/snippet}

<li class="flex gap-3 px-4 py-3" data-slot="problem-row">
	<span
		class={cn(
			'mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full',
			TONE_SOFT[tone]
		)}
	>
		<span aria-hidden="true"><Icon class="size-3.5" /></span>
	</span>
	<div class="min-w-0 flex-1">
		<div class="flex min-w-0 items-center gap-2">
			{#if subjectHref}
				<a href={subjectHref} class="type-row truncate hover:underline">{subject}</a>
			{:else}
				<span class="type-row truncate">{subject}</span>
			{/if}
			{#if item.scope}
				<Badge variant="secondary" class="shrink-0 font-normal text-muted-foreground">
					{item.scope}
				</Badge>
			{/if}
			<time
				class="type-meta ml-auto shrink-0 pl-1 tabular-nums"
				datetime={item.openedAt}
				title={`Open since ${formatFullDate(item.openedAt)}`}
			>
				{formatAge(item.openedAt)}
			</time>
		</div>
		<p class="type-meta mt-0.5 line-clamp-2 leading-snug">{item.text}</p>
		{@render action('mt-2 @md:hidden')}
	</div>
	{@render action('hidden shrink-0 self-center @md:inline-flex')}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button
					{...props}
					size="icon-sm"
					variant="ghost"
					class="-mr-1.5 shrink-0 self-start text-muted-foreground @md:self-center"
					aria-label={menuLabel}
					title={menuLabel}
					disabled={busy}
				>
					<Ellipsis />
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-48">
			{#each Object.values(SnoozeLength) as length (length)}
				<DropdownMenu.Item onclick={() => inbox.snooze(item, length)}>
					{SNOOZE_LABELS[length]}
				</DropdownMenu.Item>
			{/each}
			{#if item.mutable}
				<DropdownMenu.Item onclick={() => inbox.mute(item)}>Mute for this Title</DropdownMenu.Item>
			{/if}
			{#if inbox.canRemove(item)}
				<DropdownMenu.Separator />
				<DropdownMenu.Item variant="destructive" onclick={() => inbox.removeAndBlocklist(item)}>
					Remove & blocklist…
				</DropdownMenu.Item>
			{/if}
			{#if item.dismissible}
				<DropdownMenu.Separator />
				<DropdownMenu.Item onclick={() => inbox.dismiss(item)}>Dismiss</DropdownMenu.Item>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
</li>
