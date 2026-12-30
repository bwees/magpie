import { toast } from 'svelte-sonner';
import { apiErrorMessage, listUsers, mergeLocalAdmin, type UserResponse } from '$lib/sdk';
import type { SessionState } from './session.svelte';

export interface AccountMergeApi {
	users(): Promise<UserResponse[]>;
	merge(jellyfinUser: string): ReturnType<typeof mergeLocalAdmin>;
}

export const SDK_ACCOUNT_MERGE: AccountMergeApi = {
	users: () => listUsers(),
	merge: (jellyfinUser) => mergeLocalAdmin({ jellyfinUser })
};

/** Settings → Account: makes the local admin and one Jellyfin user the same user. */
export class AccountMerge {
	users = $state<UserResponse[]>([]);
	selectedId = $state('');
	confirming = $state(false);
	merging = $state(false);

	readonly selected = $derived(this.users.find((user) => user.id === this.selectedId));

	readonly #session: SessionState;
	readonly #api: AccountMergeApi;

	constructor(session: SessionState, api: AccountMergeApi = SDK_ACCOUNT_MERGE) {
		this.#session = session;
		this.#api = api;
	}

	/** The name of the merged Jellyfin account. */
	get mergedName(): string | undefined {
		return this.#session.user?.jellyfin ? this.#session.user.displayName : undefined;
	}

	async load(): Promise<void> {
		try {
			this.users = (await this.#api.users()).filter((user) => !user.localAdmin && !user.disabled);
		} catch (error) {
			toast.error(apiErrorMessage(error, 'Could not load users.'));
		}
	}

	async merge(): Promise<void> {
		this.merging = true;
		try {
			this.#session.signedIn(await this.#api.merge(this.selectedId));
			toast.success('Accounts merged');
		} catch (error) {
			toast.error(apiErrorMessage(error, 'Could not merge the accounts.'));
		} finally {
			this.merging = false;
			this.confirming = false;
		}
	}
}
