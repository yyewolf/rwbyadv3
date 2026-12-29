import { beforeEach, describe, expect, it, vi } from 'vitest';
import { LiveFight, type FightWorld } from './fight.svelte';
import type { InputController } from './input';
import type { PlayerSnap, RosterEntry, Skill } from './net';

const { play } = vi.hoisted(() => ({ play: vi.fn() }));
vi.mock('../sound', () => ({ play }));

const skills: Skill[] = [
	{ name: 'Slash', kind: 'melee', power: 1, cd: 1 },
	{ name: 'Rush', kind: 'dash', power: 1, cd: 1 }
];
const entry = (id: number): RosterEntry => ({
	id,
	name: `p${id}`,
	card: 'ruby',
	body: 'girl',
	pal: [],
	skills
});
const player = (over: Partial<PlayerSnap> = {}): PlayerSnap => ({
	id: 1,
	x: 100,
	y: 100,
	fx: 0,
	fy: -1,
	hp: 80,
	mhp: 100,
	au: 5,
	mau: 10,
	a: '',
	cd: [0, 0],
	rcd: 0,
	ch: 0,
	dl: 7,
	sq: 0,
	sa: 0,
	...over
});

function setup(world: Partial<FightWorld> = {}) {
	const did = vi.fn();
	const send = vi.fn();
	const input = { autoAim: true, dir: [0, 0] as [number, number] };
	const fight = new LiveFight(
		{ did },
		{ aimAtMouse: () => [1, 0], threats: () => [], collide: () => (x, y) => ({ x, y }), ...world }
	);
	fight.net = { open: true, send };
	fight.input = {
		get autoAim() {
			return input.autoAim;
		},
		moveDir: () => input.dir
	} as unknown as InputController;
	fight.welcome({
		id: 1,
		r: 12,
		speed: 160,
		rollCd: 2.5,
		semFull: 100,
		skills,
		roster: [entry(2), entry(1)],
		roll: { dist: 148, time: 0.25 },
		dash: { dist: 167, time: 0.2 }
	});
	let step = 0;
	const snapshot = (me: PlayerSnap, ph = 'fight') => {
		fight.receive({ k: ++step, ph, p: [me] }, step * 0.05);
	};
	snapshot(player());
	return { fight, did, send, input, snapshot };
}

beforeEach(() => play.mockClear());

describe('LiveFight', () => {
	it('sends a skill where it aims, and a dash where the player steers', () => {
		const { fight, send, input } = setup();
		input.dir = [-1, 0];
		fight.useSkill(0, [1, 0]);
		expect(send).toHaveBeenLastCalledWith({ t: 'sk', i: 0, fx: 1, fy: 0 });
		fight.useSkill(1, [1, 0]);
		expect(send).toHaveBeenLastCalledWith({ t: 'sk', i: 1, fx: -1, fy: 0 });
		expect(fight.pred.motion).not.toBeNull();
	});

	it('refuses to act while cooling down, knocked out or out of the fight', () => {
		const { fight, send, snapshot } = setup();
		snapshot(player({ cd: [1, 0], rcd: 1 }));
		fight.useSkill(0, [1, 0]);
		fight.roll();
		fight.semblance();
		snapshot(player({ dn: 3, ch: 100 }));
		fight.useSkill(0, [1, 0]);
		fight.roll();
		fight.semblance();
		snapshot(player({ ch: 100 }), 'won');
		fight.useSkill(0, [1, 0]);
		fight.roll();
		fight.semblance();
		expect(send).not.toHaveBeenCalled();
	});

	it('sends the new facing before a roll without a direction', () => {
		const { fight, send } = setup();
		fight.roll();
		expect(send.mock.calls.map(([m]) => m.t)).toEqual(['mv', 'roll']);
	});

	it('faces the mouse when it aims, and holds back repeated inputs', () => {
		const { fight, send, input } = setup();
		input.autoAim = false;
		fight.now = 10;
		fight.sendInput();
		fight.now = 10.06;
		fight.sendInput();
		expect(send).toHaveBeenCalledTimes(1);
		expect(fight.facing).toEqual([1, 0]);
		fight.now = 10.2;
		fight.sendInput();
		expect(send).toHaveBeenCalledTimes(2);
	});

	it('keeps the party in id order and drops who left', () => {
		const { fight } = setup();
		fight.updateHud();
		expect(fight.party.map((p) => [p.id, p.me, p.dl])).toEqual([
			[1, true, 7],
			[2, false, 0]
		]);
		expect(fight.me?.hp).toBe(80);
		fight.setRoster([entry(1)]);
		expect(fight.party.map((p) => p.id)).toEqual([1]);
	});

	it('snarls once per telegraph and shakes only for the player hurt', () => {
		const { fight } = setup();
		const tg = [{ id: 9, k: 'cone', x: 0, y: 0, dx: 0, dy: 0, r: 1, t: 0, tt: 1 }];
		const hurt = (id: number) => ({
			k: 1,
			ph: 'fight',
			p: [],
			tg,
			ev: [{ k: 'hurt', x: 0, y: 0, id }]
		});
		fight.happenings(hurt(2));
		expect(fight.shake).toBe(0);
		fight.happenings(hurt(1));
		expect(fight.shake).toBe(0.25);
		expect(play.mock.calls.filter(([s]) => s === 'snarl')).toHaveLength(1);
		expect(fight.texts).toHaveLength(2);
	});

	it('starts a cooldown on the press, not when the server answers', () => {
		const { fight, send, snapshot } = setup();
		for (let i = 0; i < 4; i++) {
			fight.useSkill(0, [1, 0]);
			fight.frame(0.016);
			snapshot(player()); // still from before the server heard of it
		}
		expect(send.mock.calls.filter(([m]) => m.t === 'sk')).toHaveLength(1);
		expect(fight.fx).toHaveLength(1);
		// The server never took it: a snapshot from later on says so.
		for (let i = 0; i < 6; i++) fight.frame(0.05);
		snapshot(player({ sq: 1, sa: 0.3 }));
		fight.useSkill(0, [1, 0]);
		expect(send.mock.calls.filter(([m]) => m.t === 'sk')).toHaveLength(2);
	});

	it('sends a turn at once, and before the roll that follows it', () => {
		const { fight, send, input } = setup();
		fight.now = 10;
		fight.sendInput();
		input.dir = [1, 0];
		fight.now = 10.001;
		fight.roll();
		expect(send.mock.calls.map(([m]) => [m.t, m.x])).toEqual([
			['mv', 0],
			['mv', 1],
			['roll', undefined]
		]);
	});
});
