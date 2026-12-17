// What the missions screen checks before asking the server, with the same
// sentences: the server still has the last word.
import type { OwnedCard } from '../activity/api';

/** Why card cannot go on an expedition of kind, or null when it can. */
export function pickRefusal(
	kind: 'mission' | 'hunt',
	card: OwnedCard,
	selectedId: string
): string | null {
	if (kind === 'hunt' && !card.grimm) return 'Hunts are for Grimm, send a character on a mission.';
	if (kind === 'mission' && card.grimm)
		return 'Missions are for characters, send a Grimm on a hunt.';
	if (card.id === selectedId) return 'Your selected card cannot leave, select another one first.';
	return null;
}

/** How long until unix seconds, from now in milliseconds: "12 min", "1 h 5 min". */
export function relTime(unix: number, now: number): string {
	const s = Math.max(0, Math.round(unix - now / 1000));
	if (s < 60) return `${s} s`;
	const m = Math.ceil(s / 60);
	if (m < 60) return `${m} min`;
	const h = Math.floor(m / 60);
	const rem = m % 60;
	return rem ? `${h} h ${rem} min` : `${h} h`;
}
