import { describe, expect, it } from 'vitest';
import { saveChannel, saveToggle } from './state';
import type { Settings } from './api';

const settings = (): Settings => ({
	player: {
		toggles: [
			{ key: 'level_up', label: 'Level up DMs', enabled: true },
			{ key: 'market', label: 'Market DMs', enabled: false }
		]
	},
	guild: {
		canManage: true,
		channelId: 'c1',
		channels: [
			{ id: 'c1', name: 'general' },
			{ id: 'c2', name: 'announcements' }
		],
		toggles: [{ key: 'arenas', label: 'Arenas', enabled: false }]
	}
});

describe('saveToggle', () => {
	it('flips the toggle before the save answers', async () => {
		const s = settings();
		let resolve!: (v: string | null) => void;
		const save = () => new Promise<string | null>((r) => (resolve = r));
		const p = saveToggle(s, 'player', 'level_up', false, save);
		expect(s.player.toggles[0].enabled).toBe(false);
		resolve(null);
		expect(await p).toBeNull();
		expect(s.player.toggles[0].enabled).toBe(false);
	});

	it('reverts a failed save and keeps the other toggles', async () => {
		const s = settings();
		const err = await saveToggle(
			s,
			'guild',
			'arenas',
			true,
			async () => 'Could not save. Try again.'
		);
		expect(err).toBe('Could not save. Try again.');
		expect(s.guild?.toggles[0].enabled).toBe(false);
		expect(s.guild?.channelId).toBe('c1');
	});

	it('keeps a saved toggle and clears the error', async () => {
		const s = settings();
		const err = await saveToggle(s, 'player', 'market', true, async () => null);
		expect(err).toBeNull();
		expect(s.player.toggles[1].enabled).toBe(true);
	});
});

describe('saveChannel', () => {
	it('keeps a saved channel', async () => {
		const s = settings();
		const err = await saveChannel(s, 'c2', async () => null);
		expect(err).toBeNull();
		expect(s.guild?.channelId).toBe('c2');
	});

	it('reverts to the previous channel when the save fails', async () => {
		const s = settings();
		const err = await saveChannel(s, 'c2', async () => 'That channel is not in this server');
		expect(err).toBe('That channel is not in this server');
		expect(s.guild?.channelId).toBe('c1');
	});
});
