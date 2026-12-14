import { describe, expect, it } from 'vitest';
import { beats, pickAfterState, total } from './reveal';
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
	it('puts the clash first and drops turn markers and aura regeneration', () => {
		const out = beats([
			ev({ k: 'turn' }),
			ev({ k: 'aura', a: 0, tg: 0, src: 'regen', amt: 5 }),
			ev({ k: 'clash', a: 0, atk: 'petal_dash', txt: 'glyph_shot' }),
			ev({ k: 'action', a: 0, atk: 'petal_dash' }),
			ev({ k: 'aura', a: 0, tg: 0, src: 'cost', amt: -10 }),
			ev({ k: 'damage', a: 0, tg: 1, atk: 'petal_dash', amt: 62, hd: 50, ad: 12 })
		]);
		expect(out.map((b) => b.kind)).toEqual(['clash', 'action', 'damage']);
		expect(out[0].text).toBe('Petal Dash beats Glyph Shot');
		expect(out[1].attack).toBe('petal_dash');
		expect(out[2]).toMatchObject({ side: 1, from: 0, amount: 62, hp: -50, aura: -12 });
	});

	it('gives each beat its duration', () => {
		const out = beats([
			ev({ k: 'clash', a: 1, atk: 'a', txt: 'b' }),
			ev({ k: 'action' }),
			ev({ k: 'dodge', a: 1 }),
			ev({ k: 'stunned', a: 0 }),
			ev({ k: 'heal', tg: 1, amt: 10 }),
			ev({ k: 'status', tg: 0, st: 'burn' })
		]);
		expect(out.map((b) => b.durationMs)).toEqual([900, 500, 500, 500, 500, 500]);
		expect(total(out)).toBe(3400);
		expect(out.map((b) => b.kind)).toEqual(['clash', 'action', 'dodge', 'stun', 'heal', 'status']);
	});

	it('ends the list at a knockout and ignores the end marker', () => {
		const out = beats([
			ev({ k: 'damage', a: 0, tg: 1, amt: 40, hd: 40 }),
			ev({ k: 'knockout', a: 0, tg: 1 }),
			ev({ k: 'damage', a: 1, tg: 0, amt: 5, hd: 5 }),
			ev({ k: 'end' })
		]);
		expect(out.map((b) => b.kind)).toEqual(['damage', 'knockout']);
		expect(out[1].side).toBe(1);
	});

	it('uses the names it is given', () => {
		const out = beats([ev({ k: 'dodge', a: 1 })], { fighter: (s) => ['Ruby', 'Weiss'][s] });
		expect(out[0].text).toBe('Weiss dodges');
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
