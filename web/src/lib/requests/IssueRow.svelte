<script lang="ts">
	import * as Avatar from '$lib/components/ui/avatar';
	import { Badge } from '$lib/components/ui/badge';
	import RelativeTime from '$lib/components/RelativeTime.svelte';
	import { plural } from '$lib/format';
	import type { IssueResponse } from '$lib/sdk';
	import IssueFixes from './IssueFixes.svelte';
	import { initials } from './requests';
	import { IssueAction, IssueStatus, KIND_LABELS, PENDING_LABELS } from './issues';
	import type { IssuesTab } from './issues-tab.svelte';

	let { issue, tab }: { issue: IssueResponse; tab: IssuesTab } = $props();

	const kind = $derived(KIND_LABELS[issue.kind as keyof typeof KIND_LABELS] ?? issue.kind);
	const pending = $derived(
		issue.status === IssueStatus.ACTION_PENDING
			? PENDING_LABELS[issue.action as IssueAction]
			: undefined
	);
	const resolved = $derived(issue.status === IssueStatus.RESOLVED);
</script>

<li class="flex flex-col gap-3 py-3 md:flex-row md:items-center md:gap-4">
	<button
		type="button"
		class="flex min-w-0 flex-1 flex-col items-start gap-1 text-left"
		onclick={() => tab.open(issue.id)}
		aria-label="Open the thread about {tab.subject(issue)}"
	>
		<div class="flex w-full min-w-0 items-center gap-2">
			<Badge variant="outline" class="shrink-0">{kind}</Badge>
			<span class="truncate font-medium">{tab.subject(issue)}</span>
		</div>
		<p class="line-clamp-2 text-sm text-muted-foreground">{issue.text}</p>
		<div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
			<Avatar.Root class="size-5">
				<Avatar.Fallback class="bg-muted text-[10px]">
					{initials(issue.reporter.displayName || '?')}
				</Avatar.Fallback>
			</Avatar.Root>
			<span class="truncate">{issue.reporter.displayName || 'Unknown user'}</span>
			<span>· <RelativeTime at={issue.createdAt} /></span>
			{#if issue.comments > 0}
				<span>· {plural(issue.comments, 'comment', 'comments')}</span>
			{/if}
		</div>
	</button>

	{#if pending || resolved}
		<div class="shrink-0">
			<Badge variant="secondary">{pending ?? 'Resolved'}</Badge>
		</div>
	{/if}

	{#if tab.canFix(issue)}
		<IssueFixes {issue} {tab} size="sm" />
	{/if}
</li>
