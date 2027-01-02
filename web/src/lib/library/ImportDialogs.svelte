<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import type { ImportsManager } from './imports-manager.svelte';
	import MapFilesDialog from './MapFilesDialog.svelte';

	/** Map files and Remove & blocklist, for each page that lists stopped imports. */
	let { imports }: { imports: ImportsManager } = $props();
</script>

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
