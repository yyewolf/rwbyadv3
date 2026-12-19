import { describe, expect, it, vi } from 'vitest';
import { COACH_KEY, forgeSteps, markSeen, seen } from './coach';

describe('forgeSteps', () => {
	it('returns the four steps', () => {
		expect(forgeSteps()).toEqual([
			'EV adds Value to a card, up to +15, even past 100%.',
			'Pay the fee, then Push. Each hit adds EV to your pile.',
			'Each push is riskier. Miss and you lose the pile.',
			'Bank to keep it. The more EV a card has, the less it gains and the more it costs.'
		]);
	});
});

describe('seen and markSeen', () => {
	it('starts unseen and remembers once marked', () => {
		const store = new Map<string, string>();
		vi.stubGlobal('localStorage', {
			getItem: (k: string) => store.get(k) ?? null,
			setItem: (k: string, v: string) => void store.set(k, v),
			removeItem: (k: string) => void store.delete(k)
		});
		try {
			expect(seen()).toBe(false);
			markSeen();
			expect(store.get('rwby.coach.forge.v1')).toBe('1');
			expect(seen()).toBe(true);
		} finally {
			vi.unstubAllGlobals();
		}
	});

	it('uses the rwby.coach.forge.v1 key', () => {
		expect(COACH_KEY).toBe('rwby.coach.forge.v1');
	});

	it('survives a throwing localStorage', () => {
		vi.stubGlobal('localStorage', {
			getItem: () => {
				throw new Error('blocked');
			},
			setItem: () => {
				throw new Error('blocked');
			},
			removeItem: () => {
				throw new Error('blocked');
			}
		});
		try {
			expect(seen()).toBe(false);
			expect(() => markSeen()).not.toThrow();
		} finally {
			vi.unstubAllGlobals();
		}
	});
});
