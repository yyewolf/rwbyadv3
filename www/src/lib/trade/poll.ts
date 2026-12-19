// A quiet background refresh: run a tick every intervalMs while the screen is
// active and the tab is visible, and catch up once when the tab shows again.
// The tick owns its errors: a throw only skips that round, the loop goes on.

export type PollOptions = {
	/** How long between rounds; the dev preview shortens it. */
	intervalMs?: number;
	/** False skips a round without fetching, for a screen the user has left. */
	active?: () => boolean;
	/** False skips a round while the tab is hidden. */
	visible?: () => boolean;
};

export type Poll = {
	/** One round now, unless one is already in flight. */
	wake(): void;
	/** Ends the loop, for when the caller unmounts. */
	stop(): void;
};

export function startPoll(tick: () => unknown, options: PollOptions = {}): Poll {
	const intervalMs = options.intervalMs ?? 30_000;
	const active = options.active ?? (() => true);
	const visible = options.visible ?? (() => typeof document === 'undefined' || !document.hidden);

	let timer: ReturnType<typeof setTimeout> | undefined;
	let running = false;
	let stopped = false;

	const schedule = () => {
		if (stopped) return;
		timer = setTimeout(() => void run(), intervalMs);
	};

	const run = async () => {
		timer = undefined;
		if (running || stopped) return;
		running = true;
		try {
			if (active() && visible()) await tick();
		} catch {
			// A failed round stays quiet; the next one retries.
		} finally {
			running = false;
			schedule();
		}
	};

	// The caller loads on mount, so the first round waits a full interval.
	schedule();

	return {
		wake() {
			if (timer !== undefined) {
				clearTimeout(timer);
				timer = undefined;
			}
			void run();
		},
		stop() {
			stopped = true;
			if (timer !== undefined) clearTimeout(timer);
		}
	};
}
