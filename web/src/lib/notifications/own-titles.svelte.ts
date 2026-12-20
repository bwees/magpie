import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	setMyPreferences,
	type MeResponse,
	type PreferencesRequest
} from '$lib/sdk';
import type { SessionState } from '$lib/session/session.svelte';

export type SavePreferences = (body: PreferencesRequest) => Promise<MeResponse>;

/** The user's choice to see only the titles in their library, in Jellyfin and in their notifications. */
export class OwnTitlesSetting {
	saving = $state(false);

	readonly #session: SessionState;
	readonly #save: SavePreferences;

	constructor(session: SessionState, save: SavePreferences = (body) => setMyPreferences(body)) {
		this.#session = session;
		this.#save = save;
	}

	get on(): boolean {
		return this.#session.user?.onlyOwnTitles ?? false;
	}

	async set(on: boolean): Promise<void> {
		this.saving = true;
		try {
			this.#session.user = await this.#save({ onlyOwnTitles: on });
		} catch (error) {
			toast.error(apiErrorMessage(error, 'Could not save your choice.'));
		} finally {
			this.saving = false;
		}
	}
}
