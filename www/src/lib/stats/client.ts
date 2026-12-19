// SSE client for /apis/stats/sse. The browser retries small hiccups on its
// own; when it gives up (readyState CLOSED, for example after a 503) we back
// off from 2 s to 30 s and keep trying forever.
import type { FeedEventKind, FeedMessage, OlderPage } from './types';

const MIN_BACKOFF_MS = 2000;
const MAX_BACKOFF_MS = 30000;
const EVENTS: FeedEventKind[] = ['snapshot', 'pulls'];

export type StatsFeed = {
	close: () => void;
};

export function createStatsFeed(
	onEvent: (kind: FeedEventKind, message: FeedMessage) => void
): StatsFeed {
	let source: EventSource | null = null;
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
			backoff = MIN_BACKOFF_MS;
		};

		es.onerror = () => {
			// Anything but CLOSED means the browser is reconnecting on its own:
			// closing the source here would end that for good.
			if (es.readyState !== EventSource.CLOSED) return;
			if (source === es) source = null;
			schedule();
		};

		for (const kind of EVENTS) {
			es.addEventListener(kind, (event: Event) => {
				const data = (event as MessageEvent).data;
				try {
					onEvent(kind, JSON.parse(data) as FeedMessage);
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
		}
	};
}

/** The page of pulls that follows the one with this key. Throws when it fails. */
export async function fetchOlder(before: string): Promise<OlderPage> {
	const response = await fetch(`/apis/stats/pulls?before=${encodeURIComponent(before)}`);
	if (!response.ok) throw new Error(`older pulls: ${response.status}`);
	return (await response.json()) as OlderPage;
}
