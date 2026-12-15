// The settings screen's state helpers. Saves are optimistic: the screen
// flips first, then these helpers call the API and revert their own change
// when it fails, leaving the error sentence for the screen to show inline.
// They mutate the live settings object so the screen keeps one truth.
import type { Settings } from './api';

export type Section = 'player' | 'guild';

function flipToggle(s: Settings, section: Section, key: string, enabled: boolean): void {
	const toggles = section === 'player' ? s.player.toggles : s.guild?.toggles;
	const t = toggles?.find((t) => t.key === key);
	if (t) t.enabled = enabled;
}

/** Flips the toggle optimistically, saves, and reverts just it when the save
 * fails. Mutates s in place; answers the error sentence, or null when saved. */
export async function saveToggle(
	s: Settings,
	section: Section,
	key: string,
	enabled: boolean,
	save: () => Promise<string | null>
): Promise<string | null> {
	flipToggle(s, section, key, enabled);
	const err = await save();
	if (err !== null) flipToggle(s, section, key, !enabled);
	return err;
}

/** Sets the announcements channel optimistically and reverts to the previous
 * one when the save fails. Mutates s in place; answers the error, or null. */
export async function saveChannel(
	s: Settings,
	channelId: string,
	save: () => Promise<string | null>
): Promise<string | null> {
	const previous = s.guild?.channelId ?? '';
	if (s.guild) s.guild.channelId = channelId;
	const err = await save();
	if (err !== null && s.guild) s.guild.channelId = previous;
	return err;
}
