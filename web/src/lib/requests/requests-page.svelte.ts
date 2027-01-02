import { toast } from 'svelte-sonner';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import {
	apiErrorMessage,
	type DiscoverDetailResponse,
	type RequestResponse,
	type StatusCountResponse
} from '$lib/sdk';
import { LoadStatus } from '$lib/load-status';
import { UNDO_TOAST_MS, showUndoToast, type UndoNotifier } from '$lib/components/undo-toast';
import type { LiveEvents } from '$lib/activity/activity-source';
import { RequestMedia } from './request-media.svelte';
import { SDK_REQUESTS_API, type RequestsApi } from './requests-api';
import {
	FILTER_STATUSES,
	ITEM_AVAILABLE_EVENT,
	ITEM_AVAILABLE_SETTLE_MS,
	REQUEST_EVENTS,
	RequestStatus,
	StatusFilter,
	TRACKING_STATUSES,
	filterCount
} from './requests';

export interface Viewer {
	id: string;
	admin: boolean;
}

/**
 * The Requests page: the status chips with their counts, the rows, and the approve, decline, retry and
 * cancel actions. Every request event refetches, so the counts stay live.
 */
export class RequestsPage {
	filter = $state(StatusFilter.PENDING);
	status = $state(LoadStatus.LOADING);
	error = $state('');
	items = $state<RequestResponse[]>([]);
	counts = $state<StatusCountResponse[]>([]);
	readonly media = new RequestMedia((kind, tmdbId) => this.#api.media(kind, tmdbId));
	/** Requests with an action in flight. */
	readonly busy = new SvelteSet<string>();

	/** Approvals that wait for their Undo time to end, keyed by request ID, each with its send. */
	readonly waiting = new SvelteMap<string, () => Promise<boolean>>();
	defaultProfileId = $state<string>();
	declining = $state<RequestResponse>();
	declineReason = $state('');
	/** The request whose Title waits for the confirm to leave the viewer's library. */
	removing = $state<RequestResponse>();

	readonly viewer: Viewer;
	readonly #api: RequestsApi;
	readonly #undo: UndoNotifier;
	#latest: Promise<unknown> | undefined;
	#defaultProfile: Promise<string | undefined> | undefined;

	constructor(
		viewer: Viewer,
		api: RequestsApi = SDK_REQUESTS_API,
		undo: UndoNotifier = showUndoToast
	) {
		this.viewer = viewer;
		this.#api = api;
		this.#undo = undo;
		this.filter = viewer.admin ? StatusFilter.PENDING : StatusFilter.ALL;
	}

	get empty(): boolean {
		return this.status === LoadStatus.READY && this.items.length === 0;
	}

	/** Undefined until the counts load. */
	count(filter: StatusFilter): number | undefined {
		if (this.status !== LoadStatus.READY && this.counts.length === 0) return undefined;
		return filterCount(this.counts, filter);
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		await this.refresh();
	}

	select(filter: StatusFilter): Promise<void> {
		this.filter = filter;
		return this.load();
	}

	/**
	 * Refetches the rows; the newest call wins when several overlap. A failed load shows the error; a
	 * failed refetch keeps the rows shown.
	 */
	async refresh(): Promise<void> {
		const request = this.#api.list(FILTER_STATUSES[this.filter]);
		this.#latest = request;
		try {
			const result = await request;
			if (this.#latest !== request) return;
			this.items = result.items;
			this.counts = result.counts;
			this.error = '';
			this.status = LoadStatus.READY;
			void this.media.load(result.items);
		} catch (error) {
			if (this.#latest !== request) return;
			this.error = apiErrorMessage(error, 'Could not load requests.');
			if (this.status === LoadStatus.LOADING || this.items.length === 0) {
				this.status = LoadStatus.ERROR;
			}
		}
	}

	mediaOf(request: RequestResponse): DiscoverDetailResponse | undefined {
		return this.media.get(request);
	}

	canDecide(request: RequestResponse): boolean {
		return this.viewer.admin && request.status === RequestStatus.PENDING;
	}

	canRetry(request: RequestResponse): boolean {
		return this.viewer.admin && request.status === RequestStatus.FAILED;
	}

	canCancel(request: RequestResponse): boolean {
		return request.requester.id === this.viewer.id && request.status === RequestStatus.PENDING;
	}

	/** The viewer's own request whose Title is in the library can leave their library. */
	canRemove(request: RequestResponse): boolean {
		return (
			request.requester.id === this.viewer.id &&
			request.titleId !== null &&
			TRACKING_STATUSES.includes(request.status as RequestStatus)
		);
	}

	askToRemove(request: RequestResponse): void {
		this.removing = request;
	}

	/** Removes the request's Title from the viewer's library, with the viewer's requests for it. */
	async removeFromLibrary(): Promise<void> {
		const request = this.removing;
		if (!request?.titleId) return;
		const titleId = request.titleId;
		const done = await this.#act(
			request,
			() => this.#api.removeFromLibrary(titleId),
			'Removed from your library'
		);
		if (done) this.removing = undefined;
	}

	/**
	 * Approves at once with no dialog: with the picked profile, or else with the default profile. The
	 * approval goes to the server when the Undo time ends, when the page closes, or when the tab hides.
	 */
	async approveWith(request: RequestResponse, profileId?: string): Promise<void> {
		if (this.busy.has(request.id)) return;
		this.busy.add(request.id);
		const profile = profileId ?? (await this.#defaultProfileFor(request));
		const send = () => {
			this.waiting.delete(request.id);
			clearTimeout(timer);
			return this.#act(request, () => this.#api.approve(request.id, profile), 'Approved');
		};
		const timer = setTimeout(() => void send(), UNDO_TOAST_MS);
		this.waiting.set(request.id, send);
		this.#undo(`Approved ${this.titleOf(request)}`, () => {
			clearTimeout(timer);
			this.waiting.delete(request.id);
			this.busy.delete(request.id);
		});
	}

	/** An approval waits for its Undo time to end. */
	isApproving(request: RequestResponse): boolean {
		return this.waiting.has(request.id);
	}

	/** Loads the default profile once per page; the request's own profile when it cannot load. */
	async #defaultProfileFor(request: RequestResponse): Promise<string> {
		return (await this.loadDefaultProfile()) ?? request.profileId;
	}

	/** The profile the main Approve button uses; the menu marks it. */
	loadDefaultProfile(): Promise<string | undefined> {
		this.#defaultProfile ??= this.#api.defaultProfile().then(
			(id) => (this.defaultProfileId = id),
			() => undefined
		);
		return this.#defaultProfile;
	}

	/** Sends the waiting approvals now. Call it when the tab hides, as the tab can close next. */
	sendWaiting(): void {
		for (const send of [...this.waiting.values()]) void send();
	}

	askToDecline(request: RequestResponse): void {
		this.declining = request;
		this.declineReason = '';
	}

	async decline(): Promise<void> {
		const request = this.declining;
		if (!request) return;
		const done = await this.#act(
			request,
			() => this.#api.decline(request.id, this.declineReason.trim()),
			'Declined'
		);
		if (done) this.declining = undefined;
	}

	retry(request: RequestResponse): Promise<boolean> {
		return this.#act(request, () => this.#api.retry(request.id), 'Approved again');
	}

	cancel(request: RequestResponse): Promise<boolean> {
		return this.#act(request, () => this.#api.cancel(request.id), 'Request cancelled');
	}

	async #act(
		request: RequestResponse,
		action: () => Promise<unknown>,
		done: string
	): Promise<boolean> {
		this.busy.add(request.id);
		try {
			await action();
			toast.success(`${done}: ${this.titleOf(request)}`);
			await this.refresh();
			return true;
		} catch (error) {
			toast.error(apiErrorMessage(error));
			return false;
		} finally {
			this.busy.delete(request.id);
		}
	}

	titleOf(request: RequestResponse): string {
		return this.mediaOf(request)?.name ?? `TMDB ${request.tmdbId}`;
	}

	/** Follows request and availability events until the returned function is called. */
	watch(live: LiveEvents): () => void {
		let settle: ReturnType<typeof setTimeout> | undefined;
		const stops = REQUEST_EVENTS.map((type) => live.on(type, () => void this.refresh()));
		stops.push(
			live.on(ITEM_AVAILABLE_EVENT, () => {
				clearTimeout(settle);
				settle = setTimeout(() => void this.refresh(), ITEM_AVAILABLE_SETTLE_MS);
			}),
			() => clearTimeout(settle)
		);
		stops.push(
			live.onReset(() => void this.refresh()),
			() => this.sendWaiting()
		);
		return () => stops.forEach((stop) => stop());
	}
}
