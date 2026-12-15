// The settings API of the Activity. Success answers plain JSON, not the
// site's envelope; errors come in the envelope, so the helpers surface the
// server's sentence for the screen to show as it is, instead of a toast the
// Activity does not render.
import { get, put } from '../request';
import type { Response } from '../types';

const BASE = '/apis/activity/settings';
const quiet = { notifyOnError: false };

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

export type Result<T> = { ok: true; data: T } | { ok: false; error: string };

// The Activity answers plain JSON on success and the envelope on errors:
// meta.success false means the error field carries the sentence.
async function run<T>(p: Promise<Response<T>>): Promise<Result<T>> {
	const res = await p;
	if (res.meta?.success === false || res.error != null) {
		return { ok: false, error: res.error?.message || 'Something went wrong. Try again.' };
	}
	if (res.data != null) return { ok: true, data: res.data };
	// Plain success body: the answer is the data itself, not the envelope.
	return { ok: true, data: res as unknown as T };
}

export const getSettings = (instance: string) =>
	run(get<Settings>(`${BASE}?${new URLSearchParams({ instance })}`, quiet));

export const setPlayerToggle = (key: string, enabled: boolean) =>
	run(put<{ toggles: Toggle[] }>(`${BASE}/player`, { key, enabled }, quiet));

export const setGuildToggle = (instance: string, key: string, enabled: boolean) =>
	run(
		put<GuildSettings>(
			`${BASE}/guild?${new URLSearchParams({ instance })}`,
			{ key, enabled },
			quiet
		)
	);

export const setGuildChannel = (instance: string, channelId: string) =>
	run(
		put<GuildSettings>(`${BASE}/guild?${new URLSearchParams({ instance })}`, { channelId }, quiet)
	);
