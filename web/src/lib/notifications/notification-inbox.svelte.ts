import { apiErrorMessage, type NotificationCreated, type NotificationResponse } from '$lib/sdk';
import { LiveEventType, type LiveEvents } from '$lib/activity/activity-source';
import { LoadStatus } from '$lib/load-status';
import { BELL_PAGE_SIZE, NotificationEvent, type NotificationSource } from './notification-source';

/**
 * The bell: unread notices first, however old, then the newest ones, with older pages on demand.
 * A notice whose problem cleared is resolved: it shows dimmed and does not count as unread.
 */
export class NotificationInbox {
	/** Unread notices, newest first. */
	unread = $state<NotificationResponse[]>([]);
	/** The newest notices, then each older page the user asked for. */
	recent = $state<NotificationResponse[]>([]);
	unreadCount = $state(0);
	status = $state(LoadStatus.LOADING);
	error = $state('');
	hasMore = $state(false);
	loadingMore = $state(false);

	readonly #source: NotificationSource;
	#latest: Promise<unknown> | undefined;

	constructor(source: NotificationSource) {
		this.#source = source;
	}

	/** Every notice once: the unread ones first, then the rest newest first. */
	get items(): NotificationResponse[] {
		const unread = this.unread.map((item) => item.id);
		return [...this.unread, ...this.recent.filter((item) => !unread.includes(item.id))];
	}

	get hasUnread(): boolean {
		return this.unreadCount > 0;
	}

	get empty(): boolean {
		return this.status === LoadStatus.READY && this.items.length === 0;
	}

	isUnread(item: NotificationResponse): boolean {
		return !item.read && !item.resolvedAt;
	}

	async load(): Promise<void> {
		this.status = LoadStatus.LOADING;
		await this.refresh();
	}

	/** dropOlder forgets the older pages, so "Show older" fetches them again with their current state. */
	async refresh(dropOlder = false): Promise<void> {
		const request = Promise.all([this.#source.list({ unread: true }), this.#source.list({})]);
		this.#latest = request;
		try {
			const [unread, recent] = await request;
			if (this.#latest !== request) return;
			this.unread = unread.notifications;
			const pagedOlder = !dropOlder && this.recent.length > BELL_PAGE_SIZE;
			const fresh = recent.notifications.map((item) => item.id);
			const kept = dropOlder ? [] : this.recent.filter((item) => !fresh.includes(item.id));
			this.recent = [...recent.notifications, ...kept];
			if (!pagedOlder) this.hasMore = recent.notifications.length === BELL_PAGE_SIZE;
			this.unreadCount = recent.unreadCount;
			this.error = '';
			this.status = LoadStatus.READY;
		} catch (error) {
			if (this.#latest !== request) return;
			this.error = apiErrorMessage(error, 'Could not load notifications.');
			if (this.status === LoadStatus.LOADING || this.items.length === 0) {
				this.status = LoadStatus.ERROR;
			}
		}
	}

	/** Loads the page of notices older than the oldest one shown. */
	async loadMore(): Promise<void> {
		const oldest = this.recent.at(-1);
		if (!oldest || this.loadingMore) return;
		this.loadingMore = true;
		try {
			const page = await this.#source.list({ before: oldest.createdAt });
			this.recent = [...this.recent, ...page.notifications];
			this.hasMore = page.notifications.length === BELL_PAGE_SIZE;
		} catch (error) {
			this.error = apiErrorMessage(error, 'Could not load older notifications.');
		} finally {
			this.loadingMore = false;
		}
	}

	async markRead(item: NotificationResponse): Promise<void> {
		if (item.read) return;
		const counted = this.isUnread(item);
		this.#setRead(item.id);
		if (counted) this.unreadCount = Math.max(0, this.unreadCount - 1);
		try {
			await this.#source.markRead(item.id);
		} catch {
			await this.refresh();
		}
	}

	async markAllRead(): Promise<void> {
		if (!this.hasUnread) return;
		for (const item of this.items) this.#setRead(item.id);
		this.unreadCount = 0;
		try {
			await this.#source.markAllRead();
		} catch {
			await this.refresh();
		}
	}

	#setRead(id: string): void {
		for (const item of [...this.unread, ...this.recent]) {
			if (item.id === id) item.read = true;
		}
	}

	/** Refetches on a new notice, a live reset and a problem change, which can resolve notices. Calls onCreated with each new one. */
	connect(live: LiveEvents, onCreated?: (created: NotificationCreated) => void): () => void {
		const refresh = () => void this.refresh();
		const stops = [
			live.on(NotificationEvent.CREATED, (message) => {
				onCreated?.(message.data as NotificationCreated);
				refresh();
			}),
			live.on(LiveEventType.ATTENTION_CHANGED, () => void this.refresh(true)),
			live.onReset(refresh)
		];
		return () => stops.forEach((stop) => stop());
	}
}
