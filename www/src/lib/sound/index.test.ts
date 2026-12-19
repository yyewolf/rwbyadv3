import { describe, expect, it, vi } from 'vitest';
import { Limiter, pickVariant } from './index';

describe('pickVariant', () => {
	it('never repeats the last variant', () => {
		for (let i = 0; i < 1000; i++) {
			const r = i / 1000;
			expect(pickVariant(3, 1, () => r)).not.toBe(1);
		}
		for (const r of [0, 1 / 3, 0.5, 2 / 3, 0.999]) {
			expect(pickVariant(3, 1, () => r)).not.toBe(1);
		}
	});

	it('returns 0 with a single variant', () => {
		expect(pickVariant(1, 0, () => 0.9)).toBe(0);
	});
});

describe('Limiter', () => {
	it('allows 4 voices then refuses, until one ends', () => {
		const lim = new Limiter();
		expect([0, 50, 100, 150, 200].map((t) => lim.allow('hit', t))).toEqual([
			true,
			true,
			true,
			true,
			false
		]);
		lim.ended('hit');
		expect(lim.allow('hit', 250)).toBe(true);
	});

	it('enforces the gap between starts', () => {
		const lim = new Limiter();
		expect(lim.allow('hit', 0)).toBe(true);
		expect(lim.allow('hit', 39)).toBe(false);
		expect(lim.allow('hit', 40)).toBe(true);
	});

	it('uses the snarl override', () => {
		const lim = new Limiter();
		expect(lim.allow('snarl', 0)).toBe(true);
		expect(lim.allow('snarl', 299)).toBe(false);
	});
});

describe('Limiter with sounds scheduled ahead', () => {
	it('lets a 10-card batch schedule every flick, 180 ms apart', () => {
		const l = new Limiter();
		const got = Array.from({ length: 10 }, (_, i) => l.allow('card-flick', 1000 + i * 180));
		expect(got.every(Boolean)).toBe(true);
	});
});

describe('mute', () => {
	it('migrates the duel mute on first read', async () => {
		vi.resetModules();
		const store = new Map([['rwby.duel.muted', '1']]);
		vi.stubGlobal('localStorage', {
			getItem: (k: string) => store.get(k) ?? null,
			setItem: (k: string, v: string) => void store.set(k, v)
		});
		try {
			const mod = await import('./index');
			expect(mod.isMuted()).toBe(true);
			expect(store.get('rwby.sound.muted')).toBe('1');
		} finally {
			vi.unstubAllGlobals();
		}
	});
});

describe('load', () => {
	it('never rejects when the index cannot be fetched', async () => {
		vi.resetModules();
		vi.stubGlobal(
			'fetch',
			vi.fn(() => Promise.reject(new Error('offline')))
		);
		try {
			const mod = await import('./index');
			await expect(mod.load('boxes')).resolves.toBeUndefined();
			expect(() => mod.play('jingle')).not.toThrow();
		} finally {
			vi.unstubAllGlobals();
		}
	});
});

describe('music', () => {
	it('asks for the bed and takes it back without a context, never throwing', async () => {
		// Views call this on mount; a browser or test env without a working
		// AudioContext must get silence, not an error.
		vi.resetModules();
		try {
			const mod = await import('./index');
			expect(() => mod.music('dungeon-music', true)).not.toThrow();
			expect(() => mod.music('dungeon-music', true)).not.toThrow();
			expect(() => mod.music('dungeon-music', false)).not.toThrow();
		} finally {
			vi.unstubAllGlobals();
		}
	});
});
