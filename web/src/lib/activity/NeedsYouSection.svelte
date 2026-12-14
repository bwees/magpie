<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import MapFilesDialog from '$lib/library/MapFilesDialog.svelte';
	import type { ActivityBoard } from './activity-board.svelte';
	import { NEEDS_YOU_ANCHOR } from './activity-links';
	import NeedsYouList from './NeedsYouList.svelte';
	import type { ProblemsInbox } from './problems-inbox.svelte';

	/** Activity's "Needs you": the same list as Home at full width, with the import dialogs it opens. */
	let { board, inbox }: { board: ActivityBoard; inbox: ProblemsInbox } = $props();

	const imports = $derived(board.imports);
</script>

<NeedsYouList {inbox} headingId="needs-you-heading" id={NEEDS_YOU_ANCHOR} />

<MapFilesDialog manager={imports} />

<ConfirmDialog
	open={imports.confirmingRemove !== undefined}
	title="Remove and blocklist {imports.confirmingRemove?.titleName ?? 'this release'}?"
	effect="Magpie deletes the download with its files, blocklists the release and looks for another."
	confirmLabel="Remove & blocklist"
	onConfirm={() => imports.confirmRemove()}
	onCancel={() => imports.cancelRemove()}
>
	<p class="font-mono text-xs break-all">{imports.confirmingRemove?.releaseName}</p>
</ConfirmDialog>
