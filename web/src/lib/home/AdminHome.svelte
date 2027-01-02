<script lang="ts">
	import { onMount } from 'svelte';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import { NEEDS_YOU_ANCHOR } from '$lib/activity/activity-links';
	import NeedsYouList from '$lib/activity/NeedsYouList.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import AddFirstTitles from '$lib/catalog/AddFirstTitles.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import LoadError from '$lib/components/LoadError.svelte';
	import { StatusTone, TONE_TEXT } from '$lib/components/status';
	import { getLive } from '$lib/live/live-client.svelte';
	import { LoadStatus } from '$lib/load-status';
	import { Route } from '$lib/navigation/nav';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import { cn } from '$lib/utils';
	import LiveNowBlock from './LiveNowBlock.svelte';
	import RecentlyActiveBlock from './RecentlyActiveBlock.svelte';
	import { RecentlyActive } from './recently-active.svelte';

	/** Home shows the first problems. The rest are on the Activity page. */
	const HOME_PROBLEM_ROWS = 5;

	const shell = getShell();
	const live = getLive();
	const directory = new TitleDirectory();
	const recent = new RecentlyActive(directory);
	const pipeline = shell.livePipeline;
	const inbox = new ProblemsInbox({ list: shell.attention, directory });

	const blocks = $derived([inbox.list.block, pipeline.block, recent.block]);
	const down = $derived(blocks.every((block) => block.status === LoadStatus.ERROR));
	const quiet = $derived(inbox.clear && pipeline.block.empty);

	function retry(): void {
		blocks.forEach((block) => void block.load());
	}

	onMount(() => {
		void recent.load();
		return recent.watch(live);
	});
</script>

{#if down}
	<LoadError what="Home" detail={recent.block.error} onRetry={retry} />
{:else if quiet && recent.block.empty}
	<AddFirstTitles />
{:else}
	<div class="flex flex-col gap-8">
		{#if quiet}
			<p class="type-row flex items-center gap-2">
				<CircleCheck class={cn('size-4', TONE_TEXT[StatusTone.DONE])} aria-hidden="true" />
				Nothing needs you and nothing is running.
			</p>
		{:else}
			<div
				class={cn(
					'grid grid-cols-1 items-start gap-8',
					!inbox.clear && 'lg:grid-cols-[minmax(0,1fr)_380px]'
				)}
			>
				<NeedsYouList
					{inbox}
					limit={HOME_PROBLEM_ROWS}
					moreHref={`${Route.ACTIVITY}#${NEEDS_YOU_ANCHOR}`}
				/>
				<LiveNowBlock {pipeline} {directory} />
			</div>
		{/if}
		<RecentlyActiveBlock {recent} />
	</div>
{/if}
