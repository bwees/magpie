import { describe, expect, it, vi } from 'vitest';
import type { HistoryEntryResponse } from '$lib/sdk';
import { HistoryCategory } from './event-kinds';
import { HistoryPage, type HistorySource } from './history-page.svelte';
import { historyQueryFrom } from './history-query';

function entry(eventId: string, titleId: string, at: string): HistoryEntryResponse {
	return {
		eventId,
		at,
		type: 'library.FileImported',
		severity: 'INFO',
		episodes: [],
		text: 'Imported',
		detail: '',
		milestone: true,
		titleId,
		titleName: titleId,
		topic: '',
		topicName: ''
	};
}

function page(history: HistorySource['history']) {
	return new HistoryPage({ history }, { category: HistoryCategory.ALL, search: '' });
}

describe('HistoryPage', () => {
	it('loads runs of the whole history', async () => {
		const history = vi.fn(async () => [
			entry('E2', 'T1', '2026-10-11T12:00:00Z'),
			entry('E1', 'T1', '2026-10-11T11:00:00Z')
		]);
		const history_ = page(history);
		await history_.load();

		expect(history).toHaveBeenCalledWith({ category: undefined, q: undefined, before: undefined });
		expect(history_.runs).toHaveLength(1);
	});

	it('asks the server for one category and a title search', async () => {
		const history = vi.fn(async () => []);
		const history_ = page(history);

		await history_.setCategory(HistoryCategory.SUBTITLES);
		await history_.search('dune');

		expect(history).toHaveBeenLastCalledWith({
			category: HistoryCategory.SUBTITLES,
			q: 'dune',
			before: undefined
		});
		expect(history_.query).toEqual({ category: HistoryCategory.SUBTITLES, search: 'dune' });
	});

	it('opens and closes the steps of a run', async () => {
		const history_ = page(async () => [entry('E1', 'T1', '2026-10-11T11:00:00Z')]);
		await history_.load();
		const run = history_.runs[0];

		history_.toggle(run.key);
		expect(history_.isOpen(run.key)).toBe(true);
		history_.toggle(run.key);
		expect(history_.isOpen(run.key)).toBe(false);
	});
});

describe('historyQueryFrom', () => {
	it('reads the filter from the link and ignores an unknown category', () => {
		expect(historyQueryFrom(new URLSearchParams('category=SYSTEM&q=gpu'))).toEqual({
			category: HistoryCategory.SYSTEM,
			search: 'gpu'
		});
		expect(historyQueryFrom(new URLSearchParams('category=NOPE'))).toEqual({
			category: HistoryCategory.ALL,
			search: ''
		});
	});
});
