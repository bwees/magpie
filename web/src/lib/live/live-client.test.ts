import type { Socket } from 'socket.io-client';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { LibraryEvent } from '$lib/library/library';
import { RequestEvent } from '$lib/requests/requests';
import { settle } from './fake-live';
import { LiveClient, LiveStatus } from './live-client.svelte';

const SEARCH = 'S1';
const TITLE = 'T1';

/** A Socket.IO socket whose server side is the test. */
class FakeSocket {
	connected = false;
	/** Whether the socket connects again by itself. */
	active = false;
	readonly watches: unknown[] = [];
	/** Answers the last watch. */
	answer: (problem?: unknown) => void = () => {};
	readonly #listeners = new Map<string, Set<(data?: unknown) => void>>();

	on(type: string, listener: (data?: unknown) => void): void {
		this.#listeners.set(type, (this.#listeners.get(type) ?? new Set()).add(listener));
	}

	off(type: string, listener: (data?: unknown) => void): void {
		this.#listeners.get(type)?.delete(listener);
	}

	connect = vi.fn(() => (this.active = true));

	disconnect(): void {
		this.receive('disconnect', 'io client disconnect');
	}

	emitWithAck(_type: string, watch: unknown): Promise<void> {
		this.watches.push(watch);
		return new Promise((resolve, reject) => {
			this.answer = (problem) => (problem ? reject(problem) : resolve());
		});
	}

	receive(type: string, data?: unknown): void {
		if (type === 'connect') this.connected = true;
		if (type === 'disconnect') this.connected = false;
		this.#listeners.get(type)?.forEach((listener) => listener(data));
	}
}

function setup(admin = true) {
	const socket = new FakeSocket();
	const onEnded = vi.fn();
	const client = new LiveClient({ admin, onEnded, socket: socket as unknown as Socket });
	const refetch = vi.fn();
	client.onReset(refetch);
	client.connect();
	return { client, socket, onEnded, refetch };
}

describe('LiveClient', () => {
	it('hands an event to the handlers of its type until they stop', () => {
		const { client, socket } = setup();
		const imported = vi.fn();
		const stop = client.on(LibraryEvent.FILE_IMPORTED, imported);

		socket.receive(LibraryEvent.FILE_IMPORTED, { title: TITLE });
		socket.receive(LibraryEvent.FILE_DELETED, { title: TITLE });
		stop();
		socket.receive(LibraryEvent.FILE_IMPORTED, { title: TITLE });

		expect(imported.mock.calls).toEqual([[{ data: { title: TITLE } }]]);
	});

	it('tells the views to refetch after each connect, when the server answered the watch', async () => {
		const { client, socket, refetch } = setup();
		expect(client.status).toBe(LiveStatus.CONNECTING);

		socket.receive('connect');
		await settle();
		expect(client.status).toBe(LiveStatus.OPEN);
		expect(socket.watches).toEqual([{ searches: [] }]);
		expect(refetch).not.toHaveBeenCalled();
		socket.answer();
		await settle();
		expect(refetch).toHaveBeenCalledOnce();

		socket.receive('disconnect', 'transport close');
		expect(client.status).toBe(LiveStatus.RECONNECTING);
		socket.receive('connect');
		socket.answer({ code: 'forbidden' });
		await settle();
		expect(refetch).toHaveBeenCalledTimes(2);
	});

	it('sends every followed search with its title, again after a reconnect', async () => {
		const { client, socket } = setup();
		await client.subscribe(SEARCH, TITLE);
		expect(socket.watches).toEqual([]);

		socket.receive('connect');
		void client.subscribe('S2', 'T2');
		client.unsubscribe(SEARCH);

		const first = { search: SEARCH, title: TITLE };
		const second = { search: 'S2', title: 'T2' };
		expect(socket.watches).toEqual([
			{ searches: [first] },
			{ searches: [first, second] },
			{ searches: [second] }
		]);
	});

	it('watches again and refetches after a request gets its title, for a requester only', async () => {
		const requester = setup(false);
		const admin = setup(true);
		for (const { socket } of [requester, admin]) {
			socket.receive('connect');
			socket.receive(RequestEvent.LINKED, {});
			socket.answer();
		}
		await settle();

		expect(requester.socket.watches).toHaveLength(2);
		expect(requester.refetch).toHaveBeenCalledOnce();
		expect(admin.socket.watches).toHaveLength(1);
	});

	describe('when the session ends', () => {
		let live: ReturnType<typeof setup>;
		beforeEach(() => (live = setup()));

		it('reports a disconnect by the server, but not a lost network', () => {
			live.socket.receive('disconnect', 'transport close');
			expect(live.onEnded).not.toHaveBeenCalled();
			live.socket.receive('disconnect', 'io server disconnect');
			expect(live.onEnded).toHaveBeenCalledOnce();
		});

		it('reports a refused sign-in, but not a server that does not answer', () => {
			live.socket.receive('connect_error', new Error('websocket error'));
			expect(live.onEnded).not.toHaveBeenCalled();
			live.socket.active = false;
			live.socket.receive('connect_error', new Error('Unauthorized'));
			expect(live.onEnded).toHaveBeenCalledOnce();
		});

		it('is closed, not ended, when the page closes it', () => {
			live.client.close();
			expect(live.client.status).toBe(LiveStatus.CLOSED);
			expect(live.onEnded).not.toHaveBeenCalled();
		});
	});
});
