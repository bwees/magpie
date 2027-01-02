<script lang="ts">
	import DetailPopover from '$lib/components/DetailPopover.svelte';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { TONE_SOFT } from '$lib/components/status';
	import * as Avatar from '$lib/components/ui/avatar';
	import { Button } from '$lib/components/ui/button';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import { titlePath } from '$lib/catalog/images';
	import type { RequestResponse } from '$lib/sdk';
	import type { ProfileOptions } from '$lib/settings/quality/profile-options.svelte';
	import { cn } from '$lib/utils';
	import ApproveButton from './ApproveButton.svelte';
	import {
		REQUEST_STATUS_TONES,
		RequestStatus,
		initials,
		scopeLabel,
		statusLabel
	} from './requests';
	import type { RequestsPage } from './requests-page.svelte';

	let {
		request,
		page,
		profiles
	}: { request: RequestResponse; page: RequestsPage; profiles: ProfileOptions } = $props();

	const media = $derived(page.mediaOf(request));
	const name = $derived(page.titleOf(request));
	const status = $derived(request.status as RequestStatus);
	const label = $derived(statusLabel(request));
	const busy = $derived(page.busy.has(request.id));
	const profileName = $derived(profiles.name(request.profileId));
	const scope = $derived(
		[scopeLabel(request.scope, request.seasons), profileName].filter(Boolean).join(' · ')
	);
	const note = $derived(request.declineReason || (page.viewer.admin && request.failureReason));
	const hasActions = $derived(
		page.canDecide(request) ||
			page.canRetry(request) ||
			page.canCancel(request) ||
			page.canRemove(request)
	);
</script>

{#snippet requester()}
	<div class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
		<Avatar.Root class="size-5">
			<Avatar.Fallback class="bg-muted text-[10px]">
				{initials(request.requester.displayName || '?')}
			</Avatar.Fallback>
		</Avatar.Root>
		<span class="truncate">{request.requester.displayName || 'Unknown user'}</span>
		<span class="shrink-0">· <RelativeTime at={request.createdAt} /></span>
	</div>
{/snippet}

{#snippet badge(className?: string)}
	<span
		class={cn(
			'inline-flex rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap',
			TONE_SOFT[REQUEST_STATUS_TONES[status]],
			className
		)}
	>
		{label}
	</span>
{/snippet}

<li class="flex flex-col gap-3 px-4 py-3 md:flex-row md:items-center md:gap-4">
	<div class="flex min-w-0 flex-1 items-start gap-3 md:items-center">
		<PosterImage src={media?.posterUrl} alt="" class="w-12 shrink-0" />
		<div class="min-w-0 flex-1">
			<div class="flex items-center gap-2">
				{#if request.titleId}
					<a href={titlePath(request.titleId)} class="truncate font-medium hover:underline"
						>{name}</a
					>
				{:else}
					<span class="truncate font-medium">{name}</span>
				{/if}
				{#if media?.year}
					<span class="shrink-0 text-sm text-muted-foreground">{media.year}</span>
				{/if}
			</div>
			<p class="truncate text-sm text-muted-foreground">{scope}</p>
			{#if note}
				<DetailPopover class="w-80 max-w-[calc(100vw-2rem)]" align="start">
					{#snippet trigger(props)}
						<button
							{...props}
							type="button"
							class="block max-w-full truncate text-left text-xs text-muted-foreground"
						>
							{note}
						</button>
					{/snippet}
					<p class="type-meta break-words">{note}</p>
				</DetailPopover>
			{/if}
			<div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1.5 lg:hidden">
				{@render badge('md:hidden')}
				{@render requester()}
			</div>
		</div>
	</div>

	<div class="hidden w-52 shrink-0 lg:block">{@render requester()}</div>
	<div class="hidden w-36 shrink-0 md:block">{@render badge()}</div>

	{#if hasActions}
		<div class="grid grid-cols-2 gap-2 md:flex md:w-52 md:shrink-0 md:justify-end">
			{#if page.canDecide(request)}
				<ApproveButton {request} {page} {profiles} />
				<Button
					size="sm"
					variant="outline"
					disabled={busy}
					onclick={() => page.askToDecline(request)}
				>
					Decline
				</Button>
			{:else if page.canRetry(request)}
				<Button size="sm" class="col-span-2" disabled={busy} onclick={() => page.retry(request)}>
					Retry
				</Button>
			{:else if page.canCancel(request)}
				<Button
					size="sm"
					variant="outline"
					class="col-span-2"
					disabled={busy}
					onclick={() => page.cancel(request)}
				>
					Cancel request
				</Button>
			{:else if page.canRemove(request)}
				<Button
					size="sm"
					variant="outline"
					class="col-span-2"
					disabled={busy}
					onclick={() => page.askToRemove(request)}
				>
					Remove from my library
				</Button>
			{/if}
		</div>
	{:else}
		<div class="hidden w-52 shrink-0 md:block"></div>
	{/if}
</li>
