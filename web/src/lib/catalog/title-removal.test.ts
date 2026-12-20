import { describe, expect, it, vi } from 'vitest';
import type { RequesterResponse } from '$lib/sdk';
import { RemovalKind, TitleRemoval, type TitleRemovalApi } from './title-removal.svelte';

vi.mock('svelte-sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const TITLE_ID = 'T1';
const ME = { id: 'U1', displayName: 'Ann' };
const BO = { id: 'U2', displayName: 'Bo' };

function removal(owners: RequesterResponse[]): { removal: TitleRemoval; api: TitleRemovalApi } {
	const api: TitleRemovalApi = {
		owners: vi.fn(async () => owners),
		remove: vi.fn(async () => ({}))
	};
	return { removal: new TitleRemoval(TITLE_ID, ME.id, api), api };
}

describe('TitleRemoval', () => {
	it('deletes the title when the viewer is its last owner', async () => {
		const { removal: r, api } = removal([ME]);

		await r.ask();

		expect(r.confirming).toBe(true);
		expect(r.kind).toBe(RemovalKind.LAST_OWNER);
		expect(r.dialog('Dune').confirmLabel).toBe('Delete title and files');
		expect(await r.remove('Dune')).toBe(true);
		expect(api.remove).toHaveBeenCalledWith(TITLE_ID);
		expect(r.confirming).toBe(false);
	});

	it('keeps the title for the other owners', async () => {
		const { removal: r } = removal([ME, BO]);

		await r.ask();

		expect(r.kind).toBe(RemovalKind.SHARED);
		expect(r.dialog('Dune').effect).toBe('Bo still has it, so its files stay on disk.');
		expect(await r.remove('Dune')).toBe(false);
	});

	it('points to Storage for a title that is not in the viewer’s library', async () => {
		const { removal: r } = removal([BO]);

		await r.ask();

		expect(r.kind).toBe(RemovalKind.NOT_OWNED);
		expect(r.dialog('Dune').confirmLabel).toBe('Open Storage');
		expect(r.dialog('Dune').effect).toBe('Bo has it. To delete it for everyone, use Storage.');
	});

	it('says when nobody has the title', async () => {
		const { removal: r } = removal([]);

		await r.ask();

		expect(r.kind).toBe(RemovalKind.NOT_OWNED);
		expect(r.dialog('Dune').effect).toBe('It is in nobody’s library. To delete it, use Storage.');
	});
});
