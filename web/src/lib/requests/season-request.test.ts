import { describe, expect, it, vi } from 'vitest';
import { LoadStatus } from '$lib/load-status';
import type { TitleSeasonsResponse } from '$lib/sdk';
import { request } from '$lib/testing/fixtures';
import { RequestScope, RequestStatus } from './requests';
import { SeasonRequest, type SeasonRequestApi } from './season-request.svelte';

const TITLE = { id: 'T1', tmdbId: 95396, name: 'Severance' };
const SEASONS: TitleSeasonsResponse = {
	seasons: [
		{ number: 1, monitored: true, requested: false },
		{ number: 2, monitored: false, requested: true },
		{ number: 3, monitored: false, requested: false }
	]
};
const quiet = { success: vi.fn(), info: vi.fn(), error: vi.fn() };

function api(overrides: Partial<SeasonRequestApi> = {}): SeasonRequestApi {
	return {
		seasons: vi.fn(async () => SEASONS),
		create: vi.fn(async () => request({ status: RequestStatus.PENDING })),
		...overrides
	};
}

describe('SeasonRequest', () => {
	it('shows which seasons Magpie monitors and which are requested', async () => {
		const picker = new SeasonRequest(() => TITLE, api(), quiet);
		await picker.start();
		expect(picker.open).toBe(true);
		expect(picker.status).toBe(LoadStatus.READY);
		expect(picker.seasons.map((season) => picker.stateLabel(season))).toEqual([
			'Monitored',
			'Requested',
			''
		]);
		expect(picker.seasons.map((season) => picker.isRequestable(season))).toEqual([
			false,
			false,
			true
		]);
	});

	it('requests only the chosen seasons', async () => {
		const seasons = api();
		const picker = new SeasonRequest(() => TITLE, seasons, quiet);
		await picker.start();
		expect(picker.canSubmit).toBe(false);

		picker.toggle(3, true);
		await picker.submit();

		expect(seasons.create).toHaveBeenCalledWith({
			kind: 'SERIES',
			tmdbId: TITLE.tmdbId,
			scope: RequestScope.SEASONS,
			seasons: [3]
		});
		expect(picker.open).toBe(false);
	});

	it('keeps the picker open with the error when the seasons do not load', async () => {
		const picker = new SeasonRequest(
			() => TITLE,
			api({ seasons: vi.fn().mockRejectedValue(new Error('down')) }),
			quiet
		);
		await picker.start();
		expect(picker.status).toBe(LoadStatus.ERROR);
		expect(picker.error).toBe('Could not load the seasons.');
	});
});
