// The settings API of the Activity. Success answers plain JSON, not the
// site's envelope; errors come in the envelope, so the helpers surface the
// server's sentence for the screen to show as it is, instead of a toast the
// Activity does not render.
import { get, put } from '../request';
import { quiet, settle } from '../result';

const BASE = '/apis/activity/settings';

export type Toggle = { key: string; label: string; enabled: boolean };
export type Channel = { id: string; name: string };
export type GuildSettings = {
	canManage: boolean;
	channelId: string;
	channels: Channel[];
	toggles: Toggle[];
};
export type Settings = {
	player: { toggles: Toggle[] };
	guild: GuildSettings | null;
};

export const getSettings = (instance: string) =>
	settle(get<Settings>(`${BASE}?${new URLSearchParams({ instance })}`, quiet));

export const setPlayerToggle = (key: string, enabled: boolean) =>
	settle(put<{ toggles: Toggle[] }>(`${BASE}/player`, { key, enabled }, quiet));

export const setGuildToggle = (instance: string, key: string, enabled: boolean) =>
	settle(
		put<GuildSettings>(
			`${BASE}/guild?${new URLSearchParams({ instance })}`,
			{ key, enabled },
			quiet
		)
	);

export const setGuildChannel = (instance: string, channelId: string) =>
	settle(
		put<GuildSettings>(`${BASE}/guild?${new URLSearchParams({ instance })}`, { channelId }, quiet)
	);
