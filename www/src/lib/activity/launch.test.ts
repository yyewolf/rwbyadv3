import { describe, expect, it } from 'vitest';
import { landingView, launchView } from './launch';

const state = { arena: { id: 'a1' }, dungeon: { id: 'r1' }, grimm: null };

describe('launchView', () => {
	it('opens nothing without a launch', () => {
		expect(launchView(null, state)).toBeNull();
	});

	it('opens a duel by id, whatever else is running', () => {
		expect(launchView({ kind: 'duel', id: 'd1' }, state)).toBe('duel');
		expect(
			launchView({ kind: 'duel', id: 'd1' }, { arena: null, dungeon: null, grimm: null })
		).toBe('duel');
	});

	it('opens the launched run only while it is the active one', () => {
		expect(launchView({ kind: 'dungeon', id: 'r1' }, state)).toBe('dungeon');
		expect(launchView({ kind: 'dungeon', id: 'r2' }, state)).toBeNull();
		expect(launchView({ kind: 'dungeon', id: 'r1' }, { ...state, dungeon: null })).toBeNull();
	});

	it('opens the launched arena only while it runs', () => {
		expect(launchView({ kind: 'arena', id: 'a1' }, state)).toBe('arena');
		expect(launchView({ kind: 'arena', id: 'a2' }, state)).toBeNull();
		expect(launchView({ kind: 'arena', id: 'a1' }, { ...state, arena: null })).toBeNull();
	});

	it('opens the Forge on the launched card, whatever else is running', () => {
		expect(launchView({ kind: 'upgrade', id: 'c1' }, state)).toBe('upgrade');
		expect(
			launchView({ kind: 'upgrade', id: 'c1' }, { arena: null, dungeon: null, grimm: null })
		).toBe('upgrade');
	});

	it('opens the launched grimm fight only while it is the active one', () => {
		const grimm = { ...state, grimm: { id: 'g1' } };
		expect(launchView({ kind: 'grimm', id: 'g1' }, grimm)).toBe('grimm');
		expect(launchView({ kind: 'grimm', id: 'g2' }, grimm)).toBeNull();
		expect(launchView({ kind: 'grimm', id: 'g1' }, { ...state, grimm: null })).toBeNull();
	});
});

describe('landingView', () => {
	const none = { arena: null, dungeon: null, duel: null, grimm: null };

	it('opens the launched game first', () => {
		expect(landingView({ kind: 'arena', id: 'a1' }, { ...state, duel: { id: 'd9' } })).toBe(
			'arena'
		);
		expect(landingView({ kind: 'duel', id: 'd1' }, none)).toBe('duel');
		expect(landingView({ kind: 'upgrade', id: 'c1' }, { ...state, duel: { id: 'd9' } })).toBe(
			'upgrade'
		);
	});

	it("opens the player's own duel without a launch", () => {
		expect(landingView(null, { ...state, duel: { id: 'd1' } })).toBe('duel');
	});

	it('falls back to the duel when the launched game is gone', () => {
		expect(landingView({ kind: 'arena', id: 'a2' }, { ...none, duel: { id: 'd1' } })).toBe('duel');
	});

	it('opens Home over a running arena or dungeon run', () => {
		expect(landingView(null, { ...state, duel: null })).toBe('home');
		expect(landingView(null, none)).toBe('home');
	});

	it("opens the player's own grimm fight without a launch, after their duel", () => {
		expect(landingView(null, { ...none, grimm: { id: 'g1' } })).toBe('grimm');
		expect(landingView(null, { ...none, duel: { id: 'd1' }, grimm: { id: 'g1' } })).toBe('duel');
	});

	it('falls back to the running games when the launched grimm fight is gone', () => {
		expect(landingView({ kind: 'grimm', id: 'g2' }, { ...none, duel: { id: 'd1' } })).toBe('duel');
		expect(landingView({ kind: 'grimm', id: 'g2' }, { ...none, grimm: { id: 'g1' } })).toBe(
			'grimm'
		);
	});
});
