import { describe, expect, it } from 'vitest';
import { linkLabel } from './bell-rows';

describe('linkLabel', () => {
	it.each([
		['/requests?issue=I1', 'Review issue'],
		['/requests', 'Review request'],
		['/activity/agents', 'View agent'],
		['/titles/T1', 'Open title'],
		['/settings/connections', 'Open connections'],
		['/activity', 'Open Activity'],
		['', '']
	])('names where %s goes: %s', (link, label) => {
		expect(linkLabel(link)).toBe(label);
	});
});
