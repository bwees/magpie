import { redirect } from '@sveltejs/kit';
import { SETTINGS_BASE } from '$lib/settings/sections';

const TEMPORARY_REDIRECT = 307;

/** Old links, such as /settings/general, open the list of sections. */
export function load() {
	redirect(TEMPORARY_REDIRECT, SETTINGS_BASE);
}
