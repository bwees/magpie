import { toast } from 'svelte-sonner';

export const UNDO_LABEL = 'Undo';
export const UNDO_TOAST_MS = 8_000;

/** The signature of showUndoToast, so a manager can take a fake in tests. */
export type UndoNotifier = (message: string, onUndo: () => void) => void;

/**
 * For an action that can be undone: do it at once, then call this. An action that cannot be undone
 * uses ConfirmDialog in its place.
 */
export function showUndoToast(message: string, onUndo: () => void): void {
	toast(message, {
		duration: UNDO_TOAST_MS,
		action: { label: UNDO_LABEL, onClick: onUndo }
	});
}
