import { toast } from 'svelte-sonner';
import { SvelteSet } from 'svelte/reactivity';
import { apiErrorMessage, apiErrorStatus, apiProblemCode, type ImportResponse } from '$lib/sdk';
import { SDK_ISSUES_API, type IssuesApi } from './issues-api';
import { ACTION_LABELS, IMPORTS_PATH, IssueAction, IssueProblem, waitingImportFor } from './issues';

/** Library's answer when the import was already removed or mapped meanwhile. */
const HTTP_CONFLICT = 409;

/** A REGRAB that waits for the user's confirm. */
export interface AskedRegrab {
	issueId: string;
	subject: string;
}

/** A REGRAB held back by a download waiting for its files to be mapped. */
export interface HeldRegrab {
	issueId: string;
	subject: string;
	download: ImportResponse;
}

/**
 * Runs an issue's fix. A REGRAB refused because a download still waits for mapping opens a warning: the
 * admin maps it in Activity → Imports, or removes it (Library's Remove & blocklist) and continues.
 */
export class IssueFix {
	asked = $state<AskedRegrab>();
	held = $state<HeldRegrab>();
	continuing = $state(false);
	/** Issues with a fix in flight. */
	readonly busy = new SvelteSet<string>();

	readonly releasePath = IMPORTS_PATH;
	readonly #api: IssuesApi;
	readonly #done: () => Promise<void>;

	constructor(done: () => Promise<void>, api: IssuesApi = SDK_ISSUES_API) {
		this.#done = done;
		this.#api = api;
	}

	/** Runs a fix at once, except a REGRAB, which blocks a release for good and so needs a confirm. */
	async ask(issueId: string, subject: string, action: IssueAction): Promise<void> {
		if (action === IssueAction.REGRAB) this.asked = { issueId, subject };
		else await this.run(issueId, subject, action);
	}

	async confirm(): Promise<void> {
		const asked = this.asked;
		this.asked = undefined;
		if (asked) await this.run(asked.issueId, asked.subject, IssueAction.REGRAB);
	}

	/** Asks for the fix and reports whether it was asked for. */
	async run(issueId: string, subject: string, action: IssueAction): Promise<boolean> {
		this.busy.add(issueId);
		try {
			await this.#api.act(issueId, action);
			toast.success(`${ACTION_LABELS[action]}: ${subject}`);
			await this.#done();
			return true;
		} catch (error) {
			const download = await this.#waitingImport(issueId, error).catch(() => undefined);
			if (download) {
				this.held = { issueId, subject, download };
			} else {
				toast.error(apiErrorMessage(error));
			}
			return false;
		} finally {
			this.busy.delete(issueId);
		}
	}

	dismiss(): void {
		this.held = undefined;
	}

	/** Removes and blocklists the waiting download, then asks for the REGRAB again. */
	async removeAndContinue(): Promise<void> {
		const held = this.held;
		if (!held) return;
		this.continuing = true;
		try {
			await this.#removeWaiting(held.download.download);
			await this.#api.act(held.issueId, IssueAction.REGRAB, true);
			toast.success(`${ACTION_LABELS[IssueAction.REGRAB]}: ${held.subject}`);
			this.held = undefined;
			await this.#done();
		} catch (error) {
			toast.error(apiErrorMessage(error));
		} finally {
			this.continuing = false;
		}
	}

	/** The import that error is about, or undefined for any other error. */
	async #waitingImport(issueId: string, error: unknown): Promise<ImportResponse | undefined> {
		if (apiProblemCode(error) !== IssueProblem.IMPORT_WAITING) return undefined;
		const [{ issue }, imports] = await Promise.all([
			this.#api.thread(issueId),
			this.#api.waitingImports()
		]);
		return waitingImportFor(issue, imports);
	}

	async #removeWaiting(downloadId: string): Promise<void> {
		try {
			await this.#api.removeWaitingImport(downloadId);
		} catch (error) {
			if (apiErrorStatus(error) !== HTTP_CONFLICT) throw error;
		}
	}
}
