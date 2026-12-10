import { describe, expect, it } from 'vitest';
import { sparkRuns } from './sparkline';

describe('sparkRuns', () => {
	it('splits the line at each gap and keeps each point at its own place', () => {
		expect(sparkRuns([1, 2, null, null, 3, 4, 5])).toEqual([
			[
				{ index: 0, value: 1 },
				{ index: 1, value: 2 }
			],
			[
				{ index: 4, value: 3 },
				{ index: 5, value: 4 },
				{ index: 6, value: 5 }
			]
		]);
	});

	it('has no run for a gap alone', () => {
		expect(sparkRuns([null])).toEqual([]);
	});
});
