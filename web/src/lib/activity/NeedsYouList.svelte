<script lang="ts">
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Eye from '@lucide/svelte/icons/eye';
	import Inbox from '@lucide/svelte/icons/inbox';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { StatusTone, TONE_TEXT } from '$lib/components/status';
	import ToneIcon from '$lib/components/ToneIcon.svelte';
	import ImportDialogs from '$lib/library/ImportDialogs.svelte';
	import RegrabWarningDialog from '$lib/requests/RegrabWarningDialog.svelte';
	import { cn } from '$lib/utils';
	import { NEEDS_YOU_ANCHOR } from './activity-links';
	import ProblemRow from './ProblemRow.svelte';
	import type { ProblemsInbox } from './problems-inbox.svelte';

	/**
	 * The one "Needs you" list, on Home and Activity. It is absent when nothing needs the user. limit
	 * keeps the first rows and links the rest to the Activity page.
	 */
	let {
		inbox,
		limit,
		moreHref
	}: {
		inbox: ProblemsInbox;
		limit?: number;
		moreHref?: string;
	} = $props();

	const HEADING_ID = 'needs-you-heading';
	const SKELETON_ROWS = 3;
	const urgent = $derived(inbox.urgent);
	const shown = $derived(limit === undefined ? urgent : urgent.slice(0, limit));
	const hidden = $derived(urgent.length - shown.length);
	const requests = $derived(inbox.requests);
	const watching = $derived(inbox.watching);
	const block = $derived(inbox.list.block);

	$effect(() => {
		if (inbox.list.items.length > 0) void inbox.resolve();
	});
</script>

{#if !inbox.clear}
	<section
		id={NEEDS_YOU_ANCHOR}
		aria-labelledby={HEADING_ID}
		class="@container scroll-mt-6"
		data-slot="needs-you"
	>
		<div class="mb-3 flex items-center gap-2">
			<h2 id={HEADING_ID} class="type-section">Needs you</h2>
			{#if inbox.ready && inbox.count > 0}
				<span
					class="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-status-action-solid px-1.5 text-xs font-semibold text-white tabular-nums"
					aria-label={`${inbox.count} problems`}
				>
					{inbox.count}
				</span>
			{/if}
		</div>

		<LoadState {block} what="what needs you" empty="" onRetry={() => inbox.list.load()}>
			{#snippet skeleton()}
				<div class="flex flex-col gap-2">
					{#each { length: SKELETON_ROWS }, i (i)}
						<Skeleton class="h-14 w-full rounded-lg" />
					{/each}
				</div>
			{/snippet}
			<div class="divide-y overflow-hidden rounded-xl border bg-card">
				{#if shown.length > 0}
					<ul class="divide-y">
						{#each shown as item (item.id)}
							<ProblemRow {item} {inbox} />
						{/each}
					</ul>
				{/if}
				{#if hidden > 0 && moreHref}
					<a
						href={moreHref}
						class="type-meta flex items-center justify-between px-4 py-2.5 hover:bg-muted/40"
					>
						{hidden} more
						<ChevronRight class="size-4" aria-hidden="true" />
					</a>
				{/if}
				{#if requests}
					<div class="flex gap-3 px-4 py-3" data-slot="requests-row">
						<ToneIcon icon={Inbox} tone={StatusTone.WAITING} />
						<div class="min-w-0 flex-1">
							<div class="type-row">
								{requests.count}
								{requests.count === 1 ? 'request waiting' : 'requests waiting'}
							</div>
							{#if requests.names.length > 0}
								<p class="type-meta truncate">{requests.names.join(', ')}</p>
							{/if}
						</div>
						<Button size="sm" href={requests.href} class="shrink-0 self-center">Review</Button>
					</div>
				{/if}
				{#if watching.length > 0}
					<button
						type="button"
						class="flex w-full items-center gap-3 bg-muted/20 px-4 py-2.5 text-left text-sm hover:bg-muted/40"
						aria-expanded={inbox.watchingOpen}
						onclick={() => inbox.toggleWatching()}
					>
						<Eye class={cn('size-4 shrink-0', TONE_TEXT[StatusTone.WAITING])} aria-hidden="true" />
						<span class="font-medium">Watching</span>
						<span class="text-muted-foreground tabular-nums">{watching.length}</span>
						<ChevronRight
							class={cn(
								'ml-auto size-4 shrink-0 text-muted-foreground transition-transform',
								inbox.watchingOpen && 'rotate-90'
							)}
							aria-hidden="true"
						/>
					</button>
					{#if inbox.watchingOpen}
						<ul class="divide-y bg-muted/10">
							{#each watching as item (item.id)}
								<ProblemRow {item} {inbox} />
							{/each}
						</ul>
					{/if}
				{/if}
			</div>
		</LoadState>
	</section>
{/if}

<RegrabWarningDialog fix={inbox.fix} />
<ImportDialogs imports={inbox.imports} />
