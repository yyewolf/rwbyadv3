import { describe, expect, it } from 'vitest';
import { DURATION_MS, beats, pickAfterState, total } from './reveal';
import type { TurnEvent } from './types';

const ev = (o: Partial<TurnEvent> & { k: string }): TurnEvent => ({
	a: 0,
	tg: 0,
	atk: '',
	st: '',
	src: '',
	txt: '',
	amt: 0,
	ad: 0,
	hd: 0,
	...o
});

describe('beats', () => {
	it('plays a whole attack as one beat', () => {
		const out = beats([
			ev({ k: 'turn' }),
			ev({ k: 'aura', src: 'regen', amt: 5 }),
			ev({ k: 'clash', a: 0, atk: 'petal_dash', txt: 'glyph_shot' }),
			ev({ k: 'action', a: 0, atk: 'petal_dash' }),
			ev({ k: 'aura', src: 'cost', amt: -10 }),
			ev({ k: 'damage', a: 0, tg: 1, atk: 'petal_dash', amt: 62, hd: 50, ad: 12 }),
			ev({ k: 'status', a: 1, tg: 1, st: 'burn', amt: 2 }),
			ev({ k: 'heal', a: 0, tg: 0, amt: 9 })
		]);
		expect(out.map((b) => b.kind)).toEqual(['clash', 'action']);
		expect(out[0].text).toBe('Fighter 1 wins the clash');
		expect(out[1].text).toBe('Petal Dash');
		expect(out[1].impacts[1]).toMatchObject({ damage: 62, hp: -50, aura: -12, statuses: ['Burn'] });
		expect(out[1].impacts[0]).toMatchObject({ heal: 9, hp: 9 });
		expect(total(out)).toBe(DURATION_MS.clash + DURATION_MS.action);
	});

	it('adds up the hits of one attack', () => {
		const [b] = beats([
			ev({ k: 'action', a: 0, atk: 'flurry' }),
			ev({ k: 'damage', a: 0, tg: 1, amt: 10, ad: 10 }),
			ev({ k: 'damage', a: 0, tg: 1, amt: 12, hd: 12 })
		]);
		expect(b.impacts[1]).toMatchObject({ damage: 22, hp: -12, aura: -10 });
	});

	it('puts a dodge on the fighter who dodged', () => {
		const [b] = beats([ev({ k: 'action', a: 0 }), ev({ k: 'dodge', a: 1, tg: 0 })]);
		expect(b.impacts[1]?.dodged).toBe(true);
		expect(b.impacts[0]).toBeNull();
	});

	it('gives status ticks their own beat, one for both fighters', () => {
		const out = beats([
			ev({ k: 'damage', a: 0, tg: 0, src: 'burn', amt: 5, hd: 5 }),
			ev({ k: 'damage', a: 1, tg: 1, src: 'burn', amt: 7, hd: 7 }),
			ev({ k: 'action', a: 0, atk: 'bite' }),
			ev({ k: 'damage', a: 0, tg: 1, atk: 'bite', src: 'attack', amt: 20, hd: 20 }),
			ev({ k: 'damage', a: 1, tg: 1, src: 'bleed', amt: 3, hd: 3 })
		]);
		expect(out.map((b) => b.text)).toEqual(['Burn', 'Bite', 'Bleed']);
		expect(out[0].impacts.map((i) => i?.damage)).toEqual([5, 7]);
		expect(out[1].impacts[1]?.damage).toBe(20);
	});

	it('leaves statuses running out to the state', () => {
		expect(beats([ev({ k: 'expire', tg: 0, st: 'burn' })])).toEqual([]);
	});

	it('names the attack in the engine swap line', () => {
		const txt = 'not enough aura for sniper_shot, used scythe_sweep instead';
		expect(beats([ev({ k: 'log', txt })])[0].text).toBe('Not enough Aura for Sniper Shot');
	});

	it('ends the list at a knockout', () => {
		const out = beats(
			[
				ev({ k: 'action', a: 0 }),
				ev({ k: 'damage', a: 0, tg: 1, amt: 40, hd: 40 }),
				ev({ k: 'knockout', a: 0, tg: 1 }),
				ev({ k: 'damage', a: 1, tg: 0, amt: 5, hd: 5 }),
				ev({ k: 'end' })
			],
			{ fighter: (s) => ['Ruby', 'Weiss'][s] }
		);
		expect(out.map((b) => b.kind)).toEqual(['action', 'knockout']);
		expect(out[1].text).toBe('Weiss is down');
	});
});

describe('pickAfterState', () => {
	it('keeps a pick the server has locked', () => {
		expect(pickAfterState('sniper_shot', true)).toBe('sniper_shot');
	});
	it('drops a pick the server does not know, e.g. lost over a reconnect', () => {
		expect(pickAfterState('sniper_shot', false)).toBeNull();
	});
});
