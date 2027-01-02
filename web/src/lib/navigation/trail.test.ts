import { describe, expect, it } from 'vitest';
import type { AfterNavigate } from '@sveltejs/kit';
import { Trail } from './trail.svelte';

type Step = Parameters<Trail['record']>[0];

const target = (path: string) =>
	({ url: new URL(path, 'http://localhost') }) as AfterNavigate['to'];

/** Opens the paths one after the other, as links. */
function visit(...paths: string[]): { trail: Trail; go: (step: Partial<Step>) => void } {
	const trail = new Trail();
	let at: AfterNavigate['to'] = null;
	const go = (step: Partial<Step>) => {
		trail.record({ type: 'link', from: at, to: at, ...step } as Step);
		at = step.to ?? at;
	};
	for (const path of paths) go({ type: at ? 'link' : 'enter', to: target(path) });
	return { trail, go };
}

describe('Trail', () => {
	it('goes back page by page after Back, and not forward again', () => {
		const { trail, go } = visit('/activity', '/activity/history', '/titles/T1');
		expect(trail.previous).toBe('/activity/history');

		go({ type: 'popstate', delta: -1, to: target('/activity/history') });
		expect(trail.previous).toBe('/activity');
		go({ type: 'popstate', delta: 1, to: target('/titles/T1') });
		expect(trail.previous).toBe('/activity/history');
	});

	it('keeps the last query of a page that changes its own link', () => {
		const { trail, go } = visit('/', '/library');
		go({ type: 'goto', to: target('/library?q=dune') });
		expect(trail.previous).toBe('/');
		go({ to: target('/titles/T1') });
		expect(trail.previous).toBe('/library?q=dune');
	});

	it('takes the first page from the first change, when it starts after that page opened', () => {
		const trail = new Trail();
		trail.record({ type: 'link', from: target('/'), to: target('/titles/T1') } as Step);
		expect(trail.previous).toBe('/');
	});

	it('knows no previous page on a direct visit, or before one', () => {
		const { trail, go } = visit('/titles/T1');
		expect(trail.previous).toBeUndefined();
		go({ type: 'popstate', delta: -1, to: target('/library') });
		expect(trail.previous).toBeUndefined();
	});
});
