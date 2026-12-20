import { toast } from 'svelte-sonner';
import {
	apiErrorMessage,
	getTitleOwners,
	removeFromMyLibrary,
	type RequesterResponse
} from '$lib/sdk';

export interface TitleRemovalApi {
	owners(titleId: string): Promise<RequesterResponse[]>;
	remove(titleId: string): Promise<unknown>;
}

export const SDK_TITLE_REMOVAL: TitleRemovalApi = {
	owners: async (titleId) => (await getTitleOwners(titleId)).owners,
	remove: (titleId) => removeFromMyLibrary(titleId)
};

/** What removing the title does for the viewer. */
export enum RemovalKind {
	/** The viewer is the last owner: the title and its files go. */
	LAST_OWNER = 'LAST_OWNER',
	/** Other users keep the title and its files. */
	SHARED = 'SHARED',
	/** The title is not in the viewer's library: only Storage deletes it for everyone. */
	NOT_OWNED = 'NOT_OWNED'
}

export interface RemovalDialog {
	title: string;
	effect: string;
	confirmLabel: string;
}

/**
 * Removing a title from the viewer's library. The title and its files stay while another user has it.
 * Storage deletes a title for everyone.
 */
export class TitleRemoval {
	confirming = $state(false);
	removing = $state(false);
	owners = $state<RequesterResponse[]>([]);

	readonly #titleId: string;
	readonly #viewer: string;
	readonly #api: TitleRemovalApi;

	constructor(titleId: string, viewer: string, api: TitleRemovalApi = SDK_TITLE_REMOVAL) {
		this.#titleId = titleId;
		this.#viewer = viewer;
		this.#api = api;
	}

	/** The names of the other users who have the title. */
	get others(): string[] {
		return this.owners
			.filter((owner) => owner.id !== this.#viewer)
			.map((owner) => owner.displayName);
	}

	get kind(): RemovalKind {
		if (!this.owners.some((owner) => owner.id === this.#viewer)) return RemovalKind.NOT_OWNED;
		return this.others.length > 0 ? RemovalKind.SHARED : RemovalKind.LAST_OWNER;
	}

	/** The confirm's text for the title called name. */
	dialog(name: string): RemovalDialog {
		const others = this.others.join(', ');
		const verb = this.others.length === 1 ? 'has' : 'have';
		switch (this.kind) {
			case RemovalKind.LAST_OWNER:
				return {
					title: `Delete ${name}?`,
					effect: 'Nobody else has this title. Magpie removes it and deletes its files from disk.',
					confirmLabel: 'Delete title and files'
				};
			case RemovalKind.SHARED:
				return {
					title: `Remove ${name} from your library?`,
					effect: `${others} still ${verb} it, so its files stay on disk.`,
					confirmLabel: 'Remove from my library'
				};
			case RemovalKind.NOT_OWNED:
				return {
					title: `${name} is not in your library`,
					effect:
						this.others.length > 0
							? `${others} ${verb} it. To delete it for everyone, use Storage.`
							: 'It is in nobody’s library. To delete it, use Storage.',
					confirmLabel: 'Open Storage'
				};
		}
	}

	/** Loads who has the title, then asks to confirm. */
	async ask(): Promise<void> {
		try {
			this.owners = await this.#api.owners(this.#titleId);
			this.confirming = true;
		} catch (error) {
			toast.error(apiErrorMessage(error, 'Could not load who has this title.'));
		}
	}

	cancel(): void {
		this.confirming = false;
	}

	/** Removes the title from the viewer's library; true when the title itself is gone. */
	async remove(name: string): Promise<boolean> {
		const gone = this.kind === RemovalKind.LAST_OWNER;
		this.removing = true;
		try {
			await this.#api.remove(this.#titleId);
			toast.success(gone ? `${name} deleted` : `${name} removed from your library`);
			this.confirming = false;
			return gone;
		} catch (error) {
			toast.error(apiErrorMessage(error, 'Could not remove the title.'));
			return false;
		} finally {
			this.removing = false;
		}
	}
}
