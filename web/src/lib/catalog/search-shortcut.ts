/** The key that moves the focus to the top-bar search. */
export const SEARCH_SHORTCUT = '/';

const TEXT_FIELDS = ['INPUT', 'TEXTAREA', 'SELECT'];

/** "/" opens the search, but not while the user types in a field or holds a modifier. */
export function isSearchShortcut(event: KeyboardEvent): boolean {
	if (event.key !== SEARCH_SHORTCUT || event.ctrlKey || event.metaKey || event.altKey) return false;
	const target = event.target as HTMLElement | null;
	if (!target) return true;
	return !TEXT_FIELDS.includes(target.tagName ?? '') && !target.isContentEditable;
}
