import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { startPoll } from './poll';

beforeEach(() => {
	vi.useFakeTimers();
});
afterEach(() => {
	vi.useRealTimers();
});

const flush = () => vi.advanceTimersByTimeAsync(0);

describe('startPoll', () => {
	it('does not tick at once, then ticks every interval', async () => {
		const tick = vi.fn();
		startPoll(tick, { intervalMs: 100 });
		await flush();
		expect(tick).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(2);
	});

	it('skips rounds while the screen is inactive', async () => {
		const tick = vi.fn();
		let active = false;
		const poll = startPoll(tick, { intervalMs: 100, active: () => active });
		await vi.advanceTimersByTimeAsync(300);
		expect(tick).not.toHaveBeenCalled();
		active = true;
		poll.wake();
		await flush();
		expect(tick).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(2);
	});

	it('skips rounds while the tab is hidden, then catches up', async () => {
		const tick = vi.fn();
		let visible = false;
		const poll = startPoll(tick, { intervalMs: 100, visible: () => visible });
		await vi.advanceTimersByTimeAsync(300);
		expect(tick).not.toHaveBeenCalled();
		visible = true;
		poll.wake();
		await flush();
		expect(tick).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(2);
	});

	it('keeps the loop alive when a round throws', async () => {
		const tick = vi.fn().mockRejectedValueOnce(new Error('offline'));
		startPoll(tick, { intervalMs: 100 });
		await vi.advanceTimersByTimeAsync(200);
		expect(tick).toHaveBeenCalledTimes(2);
	});

	it('does not stack rounds while one is in flight', async () => {
		let release!: () => void;
		const gate = new Promise<void>((r) => (release = r));
		const tick = vi.fn(() => gate);
		const poll = startPoll(tick, { intervalMs: 100 });
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(1);
		poll.wake();
		poll.wake();
		release();
		await flush();
		expect(tick).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(100);
		expect(tick).toHaveBeenCalledTimes(2);
	});

	it('stops for good', async () => {
		const tick = vi.fn();
		const poll = startPoll(tick, { intervalMs: 100 });
		poll.stop();
		await vi.advanceTimersByTimeAsync(60_000);
		poll.wake();
		await flush();
		expect(tick).not.toHaveBeenCalled();
	});
});
