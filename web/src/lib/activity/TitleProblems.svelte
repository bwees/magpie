<script lang="ts">
	import ImportDialogs from '$lib/library/ImportDialogs.svelte';
	import RegrabWarningDialog from '$lib/requests/RegrabWarningDialog.svelte';
	import { needsYou } from './attention';
	import ProblemRow from './ProblemRow.svelte';
	import type { ProblemsInbox } from './problems-inbox.svelte';

	/** The problem banner on a title page: the title's rows from "Needs you", with the same actions. */
	let { inbox, titleId }: { inbox: ProblemsInbox; titleId: string } = $props();

	const items = $derived(inbox.forTitle(titleId));

	const border = $derived(
		items.some(needsYou) ? 'border-status-action/40' : 'border-status-waiting/40'
	);

	$effect(() => {
		if (items.length > 0) void inbox.resolve();
	});
</script>

{#if items.length > 0}
	<section
		aria-label="Problems with this title"
		class={['@container overflow-hidden rounded-xl border', border]}
		data-slot="title-problems"
	>
		<ul class="divide-y">
			{#each items as item (item.id)}
				<ProblemRow {item} {inbox} named={false} />
			{/each}
		</ul>
	</section>
	<RegrabWarningDialog fix={inbox.fix} />
	<ImportDialogs imports={inbox.imports} />
{/if}
