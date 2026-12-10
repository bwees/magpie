import { beforeEach, describe, expect, it, vi } from 'vitest';
import { toast } from 'svelte-sonner';
import { showUndoToast, UNDO_LABEL, UNDO_TOAST_MS } from './undo-toast';

vi.mock('svelte-sonner', () => ({ toast: vi.fn() }));

interface UndoOptions {
	duration: number;
	action: { label: string; onClick: () => void };
}

function lastOptions(): UndoOptions {
	return vi.mocked(toast).mock.lastCall?.[1] as unknown as UndoOptions;
}

describe('showUndoToast', () => {
	beforeEach(() => vi.mocked(toast).mockClear());

	it('says what was done and offers Undo for a fixed time', () => {
		showUndoToast('Dismissed "Aftersun: no release met the profile"', vi.fn());
		expect(vi.mocked(toast).mock.lastCall?.[0]).toBe(
			'Dismissed "Aftersun: no release met the profile"'
		);
		expect(lastOptions().duration).toBe(UNDO_TOAST_MS);
		expect(lastOptions().action.label).toBe(UNDO_LABEL);
	});

	it('runs the undo when the user presses Undo', () => {
		const undo = vi.fn();
		showUndoToast('Dismissed one item', undo);
		lastOptions().action.onClick();
		expect(undo).toHaveBeenCalledOnce();
	});
});
