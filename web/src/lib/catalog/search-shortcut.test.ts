import { describe, expect, it } from 'vitest';
import { isSearchShortcut } from './search-shortcut';

function key(
	key: string,
	target: Partial<HTMLElement> = {},
	modifiers: Partial<KeyboardEvent> = {}
) {
	return {
		key,
		target,
		ctrlKey: false,
		metaKey: false,
		altKey: false,
		...modifiers
	} as KeyboardEvent;
}

describe('isSearchShortcut', () => {
	it('takes "/" on the page', () => {
		expect(isSearchShortcut(key('/', { tagName: 'BODY' }))).toBe(true);
	});

	it('leaves "/" to fields that take text, and leaves other keys alone', () => {
		expect(isSearchShortcut(key('/', { tagName: 'INPUT' }))).toBe(false);
		expect(isSearchShortcut(key('/', { tagName: 'TEXTAREA' }))).toBe(false);
		expect(isSearchShortcut(key('/', { tagName: 'DIV', isContentEditable: true }))).toBe(false);
		expect(isSearchShortcut(key('a', { tagName: 'BODY' }))).toBe(false);
		expect(isSearchShortcut(key('/', { tagName: 'BODY' }, { metaKey: true }))).toBe(false);
	});
});
