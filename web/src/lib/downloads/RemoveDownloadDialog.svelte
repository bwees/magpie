<script lang="ts">
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Switch } from '$lib/components/ui/switch';
	import type { DownloadsManager } from './downloads-manager.svelte';

	/** Put it after any sheet that opens it. The dialog and the sheet share a layer, and the last one is on top. */
	let { manager }: { manager: DownloadsManager } = $props();
</script>

<ConfirmDialog
	open={manager.confirming !== undefined}
	title={`Remove the download of ${manager.confirming?.titleName ?? ''}?`}
	effect={manager.removeEffect}
	confirmLabel={manager.confirmLabel}
	destructive={manager.deleteData}
	onConfirm={() => manager.confirmRemove()}
	onCancel={() => (manager.confirming = undefined)}
>
	<p class="font-mono text-xs break-all text-muted-foreground">
		{manager.confirming?.releaseName}
	</p>
	<div class="flex items-center justify-between gap-4">
		<label for="delete-data" class="text-sm">Also delete the downloaded data</label>
		<Switch id="delete-data" bind:checked={manager.deleteData} />
	</div>
</ConfirmDialog>
