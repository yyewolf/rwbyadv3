// SSE client for /apis/stats/sse. The browser retries small hiccups on its
// own; when it gives up (readyState CLOSED, for example after a 503) we back
// off from 2 s to 30 s and keep trying forever.
import type { FeedEventKind, FeedMessage } from './types';

const MIN_BACKOFF_MS = 2000;
const MAX_BACKOFF_MS = 30000;
const EVENTS: FeedEventKind[] = ['snapshot', 'pulls'];

export type StatsFeed = {
	close: () => void;
};

export function createStatsFeed(handlers: {
	onEvent: (kind: FeedEventKind, message: FeedMessage) => void;
	onConnected: (connected: boolean) => void;
}): StatsFeed {
	let source: EventSource | null = null;
	let connected = false;
	let backoff = MIN_BACKOFF_MS;
	let closed = false;

	function schedule() {
		setTimeout(connect, backoff);
		backoff = Math.min(backoff * 2, MAX_BACKOFF_MS);
	}

	function connect() {
		if (closed) return;

		let es: EventSource;
		try {
			es = new EventSource('/apis/stats/sse');
		} catch {
			schedule();
			return;
		}
		source = es;

		es.onopen = () => {
			connected = true;
			backoff = MIN_BACKOFF_MS;
			handlers.onConnected(true);
		};

		es.onerror = () => {
			if (connected) {
				connected = false;
				handlers.onConnected(false);
			}
			const gaveUp = es.readyState === EventSource.CLOSED;
			es.close();
			if (source === es) source = null;
			if (gaveUp) {
				console.error('SSE connection error');
				schedule();
			}
			// Otherwise the browser is already reconnecting on its own.
		};

		for (const kind of EVENTS) {
			es.addEventListener(kind, (event: Event) => {
				const data = (event as MessageEvent).data;
				try {
					handlers.onEvent(kind, JSON.parse(data) as FeedMessage);
				} catch {
					// A frame we cannot read says nothing about the next one.
				}
			});
		}
	}

	connect();

	return {
		close() {
			closed = true;
			source?.close();
			source = null;
			connected = false;
		}
	};
}
