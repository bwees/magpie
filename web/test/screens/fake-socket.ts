export const LIVE_PATH = '/api/live/';

const NEVER_MS = 1e9;

/** What a Socket.IO server sends to open a connection. The connection then stays silent. */
export const LIVE_OPEN_PACKETS = [
	`0${JSON.stringify({ sid: 'fake', upgrades: [], pingInterval: NEVER_MS, pingTimeout: NEVER_MS })}`,
	`40${JSON.stringify({ sid: 'fake' })}`
];
