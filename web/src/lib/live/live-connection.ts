import { io, type Socket } from 'socket.io-client';
import { RequestEvent } from '$lib/requests/requests';
import { apiBaseUrl, type LiveEvents } from '$lib/sdk';

const LIVE_PATH = '/api/live';
const WATCH_EVENT = 'watch';
const SERVER_DISCONNECT = 'io server disconnect';

/** Events that change the titles a requester has a request for. */
const OWN_TITLES_EVENTS = [RequestEvent.LINKED, RequestEvent.DECLINED, RequestEvent.CANCELLED];

export enum LiveStatus {
	CONNECTING = 'CONNECTING',
	OPEN = 'OPEN',
	RECONNECTING = 'RECONNECTING',
	CLOSED = 'CLOSED'
}

export type LiveEventName = keyof LiveEvents;
export interface LiveMessage<Name extends LiveEventName = LiveEventName> {
	data: LiveEvents[Name];
}
export type LiveHandler<Name extends LiveEventName = LiveEventName> = (
	message: LiveMessage<Name>
) => void;
export type ResetListener = () => void;

export interface LiveConnectionOptions {
	/** An admin gets the events of all titles, so their connection has no own titles to follow. */
	admin: boolean;
	/** Called when the server refused or ended the session. The socket does not connect again by itself. */
	onEnded: () => void;
	socket?: Socket;
}

function openSocket(): Socket {
	return io(apiBaseUrl || location.origin, {
		path: LIVE_PATH,
		transports: ['websocket'],
		autoConnect: false
	});
}

/**
 * The app-wide live socket. The server replays nothing, so after each connect it first tells the server
 * what this page watches, and then tells the views to refetch.
 */
export class LiveConnection {
	readonly #socket: Socket;
	readonly #resetListeners = new Set<ResetListener>();
	/** The title of each interactive search on the page. The title decides who may see a search. */
	readonly #searches = new Map<string, string>();
	#status = LiveStatus.CONNECTING;

	constructor({ admin, onEnded, socket = openSocket() }: LiveConnectionOptions) {
		this.#socket = socket;
		socket.on('connect', () => {
			this.status = LiveStatus.OPEN;
			void this.#enter();
		});
		socket.on('disconnect', (reason) => {
			this.status = LiveStatus.RECONNECTING;
			if (reason === SERVER_DISCONNECT) onEnded();
		});
		socket.on('connect_error', () => {
			if (!socket.active) onEnded();
		});
		if (!admin) OWN_TITLES_EVENTS.forEach((type) => this.on(type, () => void this.#enter()));
	}

	get status(): LiveStatus {
		return this.#status;
	}

	protected set status(status: LiveStatus) {
		this.#status = status;
	}

	connect(): void {
		this.#socket.connect();
	}

	close(): void {
		this.#socket.disconnect();
		this.status = LiveStatus.CLOSED;
	}

	/** Calls handler for every event of type until the returned function is called. */
	on<Name extends LiveEventName>(type: Name, handler: LiveHandler<Name>): () => void {
		const listener = (data: LiveEvents[Name]) => handler({ data });
		this.#socket.on<string>(type, listener);
		return () => this.#socket.off<string>(type, listener);
	}

	/** Calls listener when events can be missing; views should refetch. */
	onReset(listener: ResetListener): () => void {
		this.#resetListeners.add(listener);
		return () => this.#resetListeners.delete(listener);
	}

	/** Follows an interactive search. Resolves when the server sends its results to this page. */
	subscribe(search: string, title: string): Promise<void> {
		this.#searches.set(search, title);
		return this.#watch();
	}

	unsubscribe(search: string): void {
		this.#searches.delete(search);
		void this.#watch();
	}

	async #enter(): Promise<void> {
		await this.#watch();
		for (const listener of this.#resetListeners) listener();
	}

	/** Replaces what this connection gets: the searches here, and the titles the server finds for a requester. */
	async #watch(): Promise<void> {
		if (!this.#socket.connected) return;
		const searches = [...this.#searches].map(([search, title]) => ({ search, title }));
		// After a refusal the views still refetch, and their own requests show the reason.
		await this.#socket.emitWithAck(WATCH_EVENT, { searches }).catch(() => undefined);
	}
}
