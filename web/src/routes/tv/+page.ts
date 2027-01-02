import { redirect } from '@sveltejs/kit';
import { LibraryKind, libraryPath } from '$lib/catalog/library-query';

const PERMANENT_REDIRECT = 308;

export function load() {
	redirect(PERMANENT_REDIRECT, libraryPath({ kind: LibraryKind.SERIES }));
}
