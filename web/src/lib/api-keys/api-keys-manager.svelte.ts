import { toast } from 'svelte-sonner';
import { LoadStatus } from '$lib/load-status';
import {
	apiErrorMessage,
	createApiKey,
	deleteApiKey,
	listApiKeys,
	type ApiKeyResponse
} from '$lib/sdk';

/** Settings → API keys: the API keys, the dialog for a new one, and the confirm for a removal. */
export class ApiKeysManager {
	status = $state(LoadStatus.LOADING);
	error = $state('');
	keys = $state<ApiKeyResponse[]>([]);
	dialogOpen = $state(false);
	name = $state('');
	/** The text of the new key. The server never sends it again. */
	created = $state('');
	saving = $state(false);
	/** The key whose removal waits for confirmation. */
	confirming = $state<ApiKeyResponse>();

	readonly canCreate = $derived(this.name.trim() !== '' && !this.saving);

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		try {
			this.keys = await listApiKeys();
			this.status = LoadStatus.READY;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load API keys.');
			this.status = LoadStatus.ERROR;
		}
	}

	openDialog(): void {
		this.name = '';
		this.created = '';
		this.dialogOpen = true;
	}

	/** The dialog stays open while the server makes a key, because its text comes only one time. */
	setDialogOpen(open: boolean): void {
		if (!this.saving) this.dialogOpen = open;
	}

	async create(): Promise<void> {
		if (!this.canCreate) return;
		this.saving = true;
		try {
			const { key, ...row } = await createApiKey({ name: this.name.trim() });
			this.created = key;
			this.keys = [...this.keys, row];
		} catch (error) {
			toast.error('Could not create the key', { description: apiErrorMessage(error) });
		} finally {
			this.saving = false;
		}
	}

	async copy(): Promise<void> {
		try {
			await navigator.clipboard.writeText(this.created);
			toast.success('Key copied.');
		} catch {
			toast.error('Could not copy. Select the key and copy it by hand.');
		}
	}

	async deleteConfirmed(): Promise<void> {
		const target = this.confirming;
		this.confirming = undefined;
		if (!target) return;
		try {
			await deleteApiKey(target.id);
			this.keys = this.keys.filter((key) => key.id !== target.id);
		} catch (error) {
			toast.error('Could not delete the key', { description: apiErrorMessage(error) });
		}
	}
}
