import { toast } from 'svelte-sonner';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import {
	apiErrorMessage,
	dismissAttention,
	getDiscoverDetail,
	getRequest,
	getResolvedAttention,
	muteAttention,
	restoreAttention,
	retryImport,
	retryTranscodeJob,
	snoozeAttention,
	type AttentionItemResponse,
	type DiscoverDetailResponse,
	type RequestResponse
} from '$lib/sdk';
import type { TitleDirectory } from '$lib/catalog/title-directory.svelte';
import { titlePath } from '$lib/catalog/images';
import { showUndoToast } from '$lib/components/undo-toast';
import { startOfDay } from '$lib/format';
import { Route } from '$lib/navigation/nav';
import { AutomaticSearch } from '$lib/search/automatic-search.svelte';
import { IssueFix } from '$lib/requests/issue-fix.svelte';
import { SDK_ISSUES_API, type IssuesApi } from '$lib/requests/issues-api';
import { IMPORTS_PATH, IssueAction, issuePath } from '$lib/requests/issues';
import { SettingsSection, settingsPath } from '$lib/settings/sections';
import {
	ACTION_LABELS,
	AttentionAction,
	AttentionKind,
	KIND_SUBJECTS,
	SnoozeLength,
	isProblem,
	needsYou
} from './attention';
import type { AttentionList } from './attention-list.svelte';
import type { LiveEvents } from './activity-source';
import { LiveEventType } from './activity-source';

/** Where each row action goes. The SDK in the app, a fake in tests. */
export interface NeedsYouApi {
	searchAgain(titleId: string, label: string): Promise<void>;
	request(id: string): Promise<RequestResponse>;
	media(kind: string, tmdbId: number): Promise<DiscoverDetailResponse>;
	snooze(id: string, length: SnoozeLength): Promise<unknown>;
	mute(id: string): Promise<unknown>;
	dismiss(id: string): Promise<unknown>;
	/** Undoes a snooze, a dismissal or a mute. */
	restore(id: string): Promise<unknown>;
	/** Items that cleared on their own since the time. */
	resolved(since: string): Promise<AttentionItemResponse[]>;
	retryJob(jobId: string): Promise<unknown>;
	retryImport(downloadId: string): Promise<unknown>;
}

const automatic = new AutomaticSearch();

export const SDK_NEEDS_YOU_API: NeedsYouApi = {
	searchAgain: (titleId, label) => automatic.search({ titleId, label }),
	request: (id) => getRequest(id),
	media: (kind, tmdbId) => getDiscoverDetail(kind, String(tmdbId)),
	snooze: (id, length) => snoozeAttention(id, { length }),
	mute: (id) => muteAttention(id),
	dismiss: (id) => dismissAttention(id),
	restore: (id) => restoreAttention(id),
	resolved: (since) => getResolvedAttention(since),
	retryJob: (jobId) => retryTranscodeJob(jobId),
	retryImport: (downloadId) => retryImport(downloadId)
};

/** The import actions that only the Activity page can run in place, because it holds the imports. */
export interface ImportActions {
	mapFiles(downloadId: string): void;
	/** Opens the confirm for Remove & blocklist. */
	removeAndBlocklist(downloadId: string): void;
}

export const AGENTS_PATH = `${Route.ACTIVITY}/agents`;
export const CONNECTIONS_PATH = settingsPath(SettingsSection.CONNECTIONS);

/** A row's one action: a call to the item's owner, or a link. */
export interface AttentionButton {
	label: string;
	href?: string;
	run?: () => Promise<void>;
}

/** The pending requests, folded into one row at the end of the list. */
export interface RequestsRow {
	count: number;
	/** The names that are known so far. */
	names: string[];
	href: string;
}

export interface ProblemsInboxOptions {
	list: AttentionList;
	directory: TitleDirectory;
	api?: NeedsYouApi;
	issues?: IssuesApi;
	imports?: ImportActions;
	now?: () => number;
}

/**
 * The one "Needs you" list for Home, Activity and the nav badge. Problems that need the user come first,
 * then one row for pending requests, then the Watching group of problems that Magpie still retries.
 */
export class ProblemsInbox {
	readonly list: AttentionList;
	readonly directory: TitleDirectory;
	/** Items with an action in flight. */
	readonly busy = new SvelteSet<string>();
	/** Pending requests' movie or series names, by request ID. */
	readonly requestNames = new SvelteMap<string, string>();
	/** An issue's fix, with the warning for a download that still waits for mapping. */
	readonly fix: IssueFix;
	watchingOpen = $state(false);
	resolvedItems = $state<AttentionItemResponse[]>([]);

	readonly #api: NeedsYouApi;
	readonly #imports?: ImportActions;
	readonly #now: () => number;
	/** Request IDs with a name lookup in progress. */
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- a change here must not run the caller's effect again
	readonly #lookingUp = new Set<string>();

	constructor(options: ProblemsInboxOptions) {
		this.list = options.list;
		this.directory = options.directory;
		this.#api = options.api ?? SDK_NEEDS_YOU_API;
		this.#imports = options.imports;
		this.#now = options.now ?? Date.now;
		this.fix = new IssueFix(() => this.list.block.refresh(), options.issues ?? SDK_ISSUES_API);
	}

	get ready(): boolean {
		return this.list.block.ready;
	}

	/** Problems that need the user now, oldest first. */
	get urgent(): AttentionItemResponse[] {
		return this.list.items.filter((item) => isProblem(item) && needsYou(item));
	}

	get watching(): AttentionItemResponse[] {
		return this.list.items.filter((item) => isProblem(item) && !needsYou(item));
	}

	get requests(): RequestsRow | undefined {
		const pending = this.list.items.filter((item) => !isProblem(item));
		if (pending.length === 0) return undefined;
		const names = pending.flatMap((item) => {
			const name = this.requestNames.get(item.ref);
			return name ? [name] : [];
		});
		return { count: pending.length, names, href: Route.REQUESTS };
	}

	/** A title's open problems, so a link from the bell opens the title page on the fix. */
	forTitle(titleId: string): AttentionItemResponse[] {
		return this.list.items.filter((item) => isProblem(item) && item.titleId === titleId);
	}

	/** The red count. The nav badge on Home shows the same number. */
	get count(): number {
		return this.list.count;
	}

	get resolvedToday(): string[] {
		return this.resolvedItems.map((item) => this.subject(item));
	}

	toggleWatching(): void {
		this.watchingOpen = !this.watchingOpen;
	}

	/** Follows attention changes for the resolved line until the returned function is called. */
	watch(live: LiveEvents): () => void {
		void this.loadResolved();
		return live.on(LiveEventType.ATTENTION_CHANGED, () => void this.loadResolved());
	}

	async loadResolved(): Promise<void> {
		try {
			this.resolvedItems = await this.#api.resolved(startOfDay(this.#now()));
			await this.directory.ensure(this.#titles(this.resolvedItems));
		} catch {
			// The resolved line is extra information. The list stays without it.
		}
	}

	/** Looks up the titles and requests that the rows name. */
	async resolve(): Promise<void> {
		const requests = this.list.items.filter(
			(item) =>
				item.kind === AttentionKind.REQUEST_PENDING &&
				!this.requestNames.has(item.ref) &&
				!this.#lookingUp.has(item.ref)
		);
		await Promise.all([
			this.directory.ensure(this.#titles(this.list.items)),
			...requests.map(async (item) => {
				this.#lookingUp.add(item.ref);
				try {
					const request = await this.#api.request(item.ref);
					const media = await this.#api.media(request.kind, request.tmdbId);
					this.requestNames.set(item.ref, media.name);
				} catch {
					// The folded row keeps its count without this name.
				} finally {
					this.#lookingUp.delete(item.ref);
				}
			})
		]);
	}

	subject(item: AttentionItemResponse): string {
		if (item.titleId) {
			const name = this.directory.get(item.titleId)?.name;
			if (name) return name;
		}
		return item.subject || KIND_SUBJECTS[item.kind] || item.kind;
	}

	subjectHref(item: AttentionItemResponse): string | undefined {
		return item.titleId ? titlePath(item.titleId) : undefined;
	}

	button(item: AttentionItemResponse): AttentionButton {
		const action = item.action as AttentionAction;
		const label = ACTION_LABELS[action] ?? ACTION_LABELS[AttentionAction.OPEN_TITLE];
		const link = (href: string) => ({ label, href });
		const call = (run: () => Promise<unknown>) => ({ label, run: () => this.#act(item, run) });
		const fix = (fixAction: IssueAction) => ({
			label,
			run: () => this.#issueFix(item, fixAction)
		});
		const fallback = link(this.subjectHref(item) ?? Route.ACTIVITY);
		switch (action) {
			case AttentionAction.SEARCH_AGAIN:
				return call(() => this.#api.searchAgain(item.titleId ?? item.ref, this.subject(item)));
			case AttentionAction.REGRAB:
				return fix(IssueAction.REGRAB);
			case AttentionAction.RERUN_SUBTITLES:
				return fix(IssueAction.RERUN_SUBTITLES);
			case AttentionAction.OPEN_ISSUE:
				return link(issuePath(item.ref));
			case AttentionAction.RETRY:
				return item.jobId ? call(() => this.#api.retryJob(item.jobId ?? '')) : fallback;
			case AttentionAction.RETRY_IMPORT:
				return call(() => this.#api.retryImport(item.ref));
			case AttentionAction.MAP_FILES: {
				const imports = this.#imports;
				if (!imports) return link(IMPORTS_PATH);
				return { label, run: async () => imports.mapFiles(item.ref) };
			}
			case AttentionAction.APPROVE:
				return link(Route.REQUESTS);
			case AttentionAction.VIEW_AGENT:
				return link(AGENTS_PATH);
			case AttentionAction.OPEN_SETTINGS:
				return link(CONNECTIONS_PATH);
			default:
				return fallback;
		}
	}

	/** Remove & blocklist is in the row menu of a stopped import, on the page that holds the imports. */
	canRemove(item: AttentionItemResponse): boolean {
		return this.#imports !== undefined && item.kind === AttentionKind.IMPORT_STOPPED;
	}

	removeAndBlocklist(item: AttentionItemResponse): void {
		this.#imports?.removeAndBlocklist(item.ref);
	}

	snooze(item: AttentionItemResponse, length: SnoozeLength): Promise<void> {
		return this.#act(item, () => this.#api.snooze(item.id, length), 'Snoozed');
	}

	mute(item: AttentionItemResponse): Promise<void> {
		if (!item.mutable) return Promise.resolve();
		return this.#act(item, () => this.#api.mute(item.id), 'Muted');
	}

	dismiss(item: AttentionItemResponse): Promise<void> {
		if (!item.dismissible) return Promise.resolve();
		return this.#act(item, () => this.#api.dismiss(item.id), 'Dismissed');
	}

	async #restore(item: AttentionItemResponse): Promise<void> {
		try {
			await this.#api.restore(item.id);
			await this.list.block.refresh();
		} catch (error) {
			toast.error(apiErrorMessage(error));
		}
	}

	async #issueFix(item: AttentionItemResponse, action: IssueAction): Promise<void> {
		this.busy.add(item.id);
		try {
			await this.fix.run(item.ref, this.subject(item), action);
		} finally {
			this.busy.delete(item.id);
		}
	}

	async #act(
		item: AttentionItemResponse,
		action: () => Promise<unknown>,
		done?: string
	): Promise<void> {
		const subject = this.subject(item);
		this.busy.add(item.id);
		try {
			await action();
			await this.list.block.refresh();
			if (done) showUndoToast(`${done}: ${subject}`, () => void this.#restore(item));
		} catch (error) {
			toast.error(apiErrorMessage(error));
		} finally {
			this.busy.delete(item.id);
		}
	}

	#titles(items: AttentionItemResponse[]): string[] {
		return items.flatMap((item) => (item.titleId ? [item.titleId] : []));
	}
}
