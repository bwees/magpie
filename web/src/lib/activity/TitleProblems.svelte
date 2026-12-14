<script lang="ts">
	import RegrabWarningDialog from '$lib/requests/RegrabWarningDialog.svelte';
	import ProblemRow from './ProblemRow.svelte';
	import type { ProblemsInbox } from './problems-inbox.svelte';

	/** The problem banner on a title page: the title's rows from "Needs you", with the same actions. */
	let { inbox, titleId }: { inbox: ProblemsInbox; titleId: string } = $props();

	const items = $derived(inbox.forTitle(titleId));

	$effect(() => {
		if (items.length > 0) void inbox.resolve();
	});
</script>

{#if items.length > 0}
	<section
		aria-label="Problems with this title"
		class="@container overflow-hidden rounded-xl border border-status-action/40"
		data-slot="title-problems"
	>
		<ul class="divide-y">
			{#each items as item (item.id)}
				<ProblemRow {item} {inbox} />
			{/each}
		</ul>
	</section>
	<RegrabWarningDialog fix={inbox.fix} />
{/if}
