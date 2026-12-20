<script lang="ts">
	import { onMount } from 'svelte';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import { StatusTone, TONE_SOFT, TONE_TEXT } from '$lib/components/status';
	import { Route } from '$lib/navigation/nav';
	import { cn } from '$lib/utils';
	import LoadState from '$lib/components/LoadState.svelte';
	import { Badge } from '$lib/components/ui/badge';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { titlePath } from '$lib/catalog/images';
	import PosterImage from '$lib/catalog/PosterImage.svelte';
	import { getLive } from '$lib/live/live-client.svelte';
	import { CardState } from '$lib/requests/search-requests.svelte';
	import { scopeLabel } from '$lib/requests/requests';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import { MyRequests } from './my-requests.svelte';
	import { Trending } from './trending.svelte';

	let { userId }: { userId: string } = $props();

	const SKELETON_ROWS = 3;
	const SKELETON_POSTERS = 6;

	const shell = getShell();
	const live = getLive();
	const requests = shell.searchRequests;
	const mine = $derived(new MyRequests(userId));
	const trending = new Trending();

	onMount(() => {
		void trending.load();
		void requests.load(userId);
	});

	$effect(() => {
		void mine.load();
		return mine.watch(live);
	});
</script>

<div class="flex flex-col gap-8">
	<section aria-labelledby="my-requests">
		<div class="mb-3 flex items-center justify-between gap-2">
			<h2 id="my-requests" class="type-section">Your recent requests</h2>
			<Button href={Route.REQUESTS} variant="ghost" size="sm" class="-mr-2 text-muted-foreground">
				See all
				<ArrowRight />
			</Button>
		</div>
		<LoadState
			block={mine.block}
			what="your requests"
			empty="You haven't requested anything yet; pick a title below or search for one."
			onRetry={() => mine.load()}
		>
			{#snippet skeleton()}
				<div class="flex flex-col gap-2">
					{#each { length: SKELETON_ROWS }, i (i)}
						<Skeleton class="h-16 w-full rounded-lg" />
					{/each}
				</div>
			{/snippet}
			<ul class="divide-y rounded-xl border bg-card">
				{#each mine.recent as request (request.id)}
					{@const media = mine.mediaOf(request)}
					{@const badge = mine.badge(request)}
					<li class="flex items-center gap-3 px-3 py-2">
						<PosterImage src={media?.posterUrl} alt="" class="w-10 shrink-0" />
						<div class="min-w-0 flex-1">
							{#if request.titleId}
								<a
									href={titlePath(request.titleId)}
									class="block truncate text-sm font-medium hover:underline"
								>
									{mine.nameOf(request)}
								</a>
							{:else}
								<span class="block truncate text-sm font-medium">{mine.nameOf(request)}</span>
							{/if}
							<span class="type-meta block truncate">
								{scopeLabel(request.scope, request.seasons)}
							</span>
							{#if badge.detail}
								<span
									class={cn(
										'block text-xs break-words',
										badge.failed ? TONE_TEXT[StatusTone.ACTION] : 'text-muted-foreground'
									)}
								>
									{badge.detail}
								</span>
							{/if}
						</div>
						<Badge variant="secondary" class={cn('shrink-0', TONE_SOFT[mine.tone(request)])}>
							{badge.label}
						</Badge>
					</li>
				{/each}
			</ul>
		</LoadState>
	</section>

	<section aria-labelledby="trending">
		<h2 id="trending" class="type-section mb-3">Trending this week</h2>
		<LoadState
			block={trending.block}
			what="trending titles"
			empty="TMDB lists nothing trending right now."
			onRetry={() => trending.load()}
		>
			{#snippet skeleton()}
				<div class="flex gap-3 overflow-hidden">
					{#each { length: SKELETON_POSTERS }, i (i)}
						<Skeleton class="aspect-[2/3] w-32 shrink-0 rounded-md" />
					{/each}
				</div>
			{/snippet}
			<ul class="-mx-4 flex gap-3 overflow-x-auto px-4 pb-2 md:mx-0 md:px-0">
				{#each trending.items as item (`${item.kind}-${item.tmdbId}`)}
					{@const state = requests.stateOf(item)}
					<li class="flex w-28 shrink-0 flex-col gap-1 sm:w-32">
						<PosterImage src={item.posterUrl} alt={item.name} />
						<span class="truncate text-xs font-medium" title={item.name}>{item.name}</span>
						<span class="text-[11px] text-muted-foreground">{item.year || '—'}</span>
						{#if state === CardState.IN_LIBRARY && item.titleId}
							<Badge href={titlePath(item.titleId)} variant="secondary" class="w-full"
								>In library</Badge
							>
						{:else if state === CardState.REQUESTED}
							<Badge variant="outline" class="w-full">Requested</Badge>
						{:else}
							<Button
								size="xs"
								class="w-full"
								disabled={requests.isSending(item)}
								onclick={() => requests.request(item)}
							>
								Request
							</Button>
						{/if}
					</li>
				{/each}
			</ul>
		</LoadState>
	</section>
</div>
