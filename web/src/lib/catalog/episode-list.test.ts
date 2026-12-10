import { describe, expect, it } from 'vitest';
import { EpisodeList } from './episode-list.svelte';

describe('EpisodeList', () => {
	it('opens the newest season first and toggles seasons and episodes', () => {
		const list = new EpisodeList();
		list.openNewest([3, 2, 1]);
		expect(list.isSeasonOpen(3)).toBe(true);
		expect(list.isSeasonOpen(2)).toBe(false);

		list.toggleSeason(2);
		list.toggleSeason(3);
		expect(list.isSeasonOpen(2)).toBe(true);
		expect(list.isSeasonOpen(3)).toBe(false);

		list.toggleEpisode('E1');
		expect(list.isEpisodeOpen('E1')).toBe(true);
		list.toggleEpisode('E1');
		expect(list.isEpisodeOpen('E1')).toBe(false);
	});

	it('opens the newest season only once, so a reload keeps what the user closed', () => {
		const list = new EpisodeList();
		list.openNewest([2, 1]);
		list.toggleSeason(2);
		list.openNewest([2, 1]);
		expect(list.isSeasonOpen(2)).toBe(false);
	});
});
