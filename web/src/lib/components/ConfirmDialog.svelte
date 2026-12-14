<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as AlertDialog from '$lib/components/ui/alert-dialog';

	/**
	 * The confirm for an action that cannot be undone. Cancel is the safe default. An action that
	 * can be undone does not use it: do the action at once and call showUndoToast.
	 */
	let {
		open,
		title,
		effect,
		confirmLabel,
		cancelLabel = 'Cancel',
		destructive = true,
		busy = false,
		onConfirm,
		onCancel,
		children
	}: {
		open: boolean;
		/** Names the target: "Remove /media/movies?" */
		title: string;
		/** Says what happens: "212 titles in it stop being tracked." */
		effect: string;
		/** Names the action: "Delete 3 files". */
		confirmLabel: string;
		cancelLabel?: string;
		destructive?: boolean;
		/** Disables both buttons while the action runs. */
		busy?: boolean;
		onConfirm: () => void;
		onCancel: () => void;
		/** More facts about the target, such as a file path. */
		children?: Snippet;
	} = $props();
</script>

<AlertDialog.Root
	{open}
	onOpenChange={(next) => {
		if (!next && !busy) onCancel();
	}}
>
	<AlertDialog.Content data-slot="confirm-dialog">
		<AlertDialog.Header>
			<AlertDialog.Title>{title}</AlertDialog.Title>
			<AlertDialog.Description>{effect}</AlertDialog.Description>
		</AlertDialog.Header>
		{@render children?.()}
		<AlertDialog.Footer>
			<AlertDialog.Cancel disabled={busy}>{cancelLabel}</AlertDialog.Cancel>
			<AlertDialog.Action
				variant={destructive ? 'destructive-solid' : 'default'}
				disabled={busy}
				onclick={onConfirm}
			>
				{confirmLabel}
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
