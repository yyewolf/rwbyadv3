import { describe, expect, it } from 'vitest';
import { launchView } from './launch';

const state = { arena: { id: 'a1' }, dungeon: { id: 'r1' } };

describe('launchView', () => {
	it('opens nothing without a launch', () => {
		expect(launchView(null, state)).toBeNull();
	});

	it('opens a duel by id, whatever else is running', () => {
		expect(launchView({ kind: 'duel', id: 'd1' }, state)).toBe('duel');
		expect(launchView({ kind: 'duel', id: 'd1' }, { arena: null, dungeon: null })).toBe('duel');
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
});
