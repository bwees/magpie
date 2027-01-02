<script lang="ts">
	import { Button, type ButtonSize } from '$lib/components/ui/button';
	import type { IssueResponse } from '$lib/sdk';
	import { ACTION_LABELS, ISSUE_FIXES } from './issues';
	import type { IssuesTab } from './issues-tab.svelte';

	/** The fixes for one open issue. The usual one is the filled button. */
	let { issue, tab, size }: { issue: IssueResponse; tab: IssuesTab; size?: ButtonSize } = $props();

	const fixes = $derived(ISSUE_FIXES[issue.kind] ?? []);
</script>

<div class="flex flex-row-reverse gap-2 *:flex-1 md:shrink-0 md:*:flex-none">
	{#each fixes as fix, i (fix)}
		<Button
			{size}
			variant={i === 0 ? 'default' : 'outline'}
			disabled={tab.busy(issue)}
			onclick={() => tab.act(issue, fix)}
		>
			{ACTION_LABELS[fix]}
		</Button>
	{/each}
</div>
