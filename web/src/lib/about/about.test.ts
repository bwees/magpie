import { describe, expect, it } from 'vitest';
import { aboutFacts } from './about';

describe('aboutFacts', () => {
	it('shows the version and the build date in one row', () => {
		expect(aboutFacts({ version: '0.12.0', buildDate: '2026-12-01T10:00:00Z' }, 'UTC')).toEqual([
			'Version 0.12.0',
			'Built Dec 1, 2026'
		]);
	});

	it('leaves out a build date the server does not know', () => {
		expect(aboutFacts({ version: 'dev' }, 'UTC')).toEqual(['Version dev']);
	});
});
