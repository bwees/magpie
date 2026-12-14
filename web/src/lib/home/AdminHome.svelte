<script lang="ts">
	import { onMount } from 'svelte';
	import { NEEDS_YOU_ANCHOR } from '$lib/activity/activity-links';
	import NeedsYouList from '$lib/activity/NeedsYouList.svelte';
	import { ProblemsInbox } from '$lib/activity/problems-inbox.svelte';
	import { TitleDirectory } from '$lib/catalog/title-directory.svelte';
	import { getLive } from '$lib/live/live-client.svelte';
	import { Route } from '$lib/navigation/nav';
	import { getShell } from '$lib/shell/shell-state.svelte';
	import LiveNowBlock from './LiveNowBlock.svelte';
	import RecentlyActiveBlock from './RecentlyActiveBlock.svelte';
	import { RecentlyActive } from './recently-active.svelte';

	/** Home shows the first problems. The rest are on the Activity page. */
	const HOME_PROBLEM_ROWS = 5;

	const shell = getShell();
	const live = getLive();
	const directory = new TitleDirectory();
	const recent = new RecentlyActive(directory);
	const inbox = new ProblemsInbox({ list: shell.attention, directory });

	onMount(() => {
		void recent.load();
		const stops = [recent.watch(live), inbox.watch(live)];
		return () => stops.forEach((stop) => stop());
	});
</script>

<div class="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,1fr)_380px]">
	<div class="order-last min-w-0 lg:order-none">
		<RecentlyActiveBlock {recent} />
	</div>
	<aside class="flex min-w-0 flex-col gap-8">
		<NeedsYouList
			{inbox}
			headingId="needs-you"
			limit={HOME_PROBLEM_ROWS}
			moreHref={`${Route.ACTIVITY}#${NEEDS_YOU_ANCHOR}`}
		/>
		<LiveNowBlock pipeline={shell.livePipeline} {directory} />
	</aside>
</div>
