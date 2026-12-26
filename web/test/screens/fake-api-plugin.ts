import { createHash } from 'node:crypto';
import type { IncomingMessage } from 'node:http';
import type { Plugin } from 'vite';
import type { FakeApi } from './fake-api.ts';
import { LIVE_OPEN_PACKETS, LIVE_PATH } from './fake-socket.ts';

const FAKE_API_MODULE = '/test/screens/fake-api.ts';
const API_PREFIX = '/api/';
const REQUESTER_ROLE = 'requester';
const NOT_FOUND = 404;
const DEFAULT_METHOD = 'GET';
const URL_BASE = 'http://localhost';
/** The first byte of a WebSocket frame. For a text below 126 bytes, the length and the text follow. */
const SHORT_TEXT_FRAME = 0x81;
/** The fixed key that RFC 6455 adds to the client key to accept a WebSocket handshake. */
const WEBSOCKET_GUID = '258EAFA5-E914-47DA-95CA-C5AB0DC85B11';

async function readJson(request: IncomingMessage): Promise<unknown> {
	const chunks: Buffer[] = [];
	for await (const chunk of request) chunks.push(chunk as Buffer);
	const text = Buffer.concat(chunks).toString();
	return text ? JSON.parse(text) : undefined;
}

/** Answers /api from the screen test data, so the dev server runs with no Magpie server. */
export function fakeApiPlugin(): Plugin {
	return {
		name: 'magpie-fake-api',
		apply: 'serve',
		configureServer(server) {
			let api: Promise<FakeApi> | undefined;
			const load = async () => {
				const { FakeApi } = await server.ssrLoadModule(FAKE_API_MODULE);
				const fake: FakeApi = new FakeApi();
				fake.signIn(process.env.FAKE_API_ROLE === REQUESTER_ROLE);
				return fake;
			};

			server.middlewares.use(async (request, response, next) => {
				if (!request.url?.startsWith(API_PREFIX)) return next();
				const method = request.method ?? DEFAULT_METHOD;
				const url = new URL(request.url, URL_BASE);
				const answer = (await (api ??= load())).answer(method, url, await readJson(request));
				if (answer.status === NOT_FOUND) {
					server.config.logger.warn(`Fake API has no answer for ${method} ${request.url}`);
				}
				response.writeHead(answer.status, { 'content-type': answer.contentType });
				response.end(answer.body);
			});

			// The live socket opens and stays silent, as in the screen tests.
			server.httpServer?.on('upgrade', (request, socket) => {
				if (!request.url?.startsWith(LIVE_PATH)) return;
				const accept = createHash('sha1')
					.update(`${request.headers['sec-websocket-key']}${WEBSOCKET_GUID}`)
					.digest('base64');
				socket.on('error', () => socket.destroy());
				socket.write(
					`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`
				);
				for (const packet of LIVE_OPEN_PACKETS) {
					socket.write(Buffer.from([SHORT_TEXT_FRAME, packet.length, ...Buffer.from(packet)]));
				}
			});
		}
	};
}
