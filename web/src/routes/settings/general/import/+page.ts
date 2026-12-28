import { redirect } from '@sveltejs/kit';
import { MIGRATION_PATH } from '$lib/migration/migration';

const PERMANENT_REDIRECT = 308;

export function load() {
	redirect(PERMANENT_REDIRECT, MIGRATION_PATH);
}
