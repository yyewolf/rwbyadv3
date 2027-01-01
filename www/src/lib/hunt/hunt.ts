import { get } from '../request';
import type { Response } from '../types';

/** A team of the vote, or the goal that releases it once the vote closed. */
export type HuntTeam = { name: string; share: number; goal: number; released: boolean };

/** GET /apis/hunt: the community hunt as everybody sees it. */
export type Hunt = {
	name: string;
	status: 'scheduled' | 'voting' | 'hunting' | 'finished' | 'canceled';
	/** When the current phase ends. */
	endsAt: string;
	/** How many teams the vote picks. */
	picks: number;
	voters: number;
	wins: number;
	teams: HuntTeam[];
};

/** The hunt to show, null when there is none. A failure stays quiet. */
export function getHunt(): Promise<Response<Hunt | null>> {
	return get<Hunt | null>('/apis/hunt', { notifyOnError: false });
}

/** The time left in its two biggest units: "2 d 4 h", "3 h 10 min". */
export function timeLeft(endsAt: string, now: number): string {
	const min = Math.max(0, Math.ceil((Date.parse(endsAt) - now) / 60_000));
	const d = Math.floor(min / 1440);
	const h = Math.floor((min % 1440) / 60);
	const m = min % 60;
	if (d) return h ? `${d} d ${h} h` : `${d} d`;
	if (h) return m ? `${h} h ${m} min` : `${h} h`;
	return `${m} min`;
}

/** The goal being hunted: the first one not reached, or the last of all. */
export function nextGoal(hunt: Hunt): HuntTeam | undefined {
	return hunt.teams.find((t) => !t.released) ?? hunt.teams.at(-1);
}

/** Typed goals ("10, 25, 50") as rising whole numbers, or null. */
export function parseGoals(text: string): number[] | null {
	const parts = text.trim().split(/[\s,]+/);
	if (!parts.every((p) => /^\d+$/.test(p))) return null;
	const goals = parts.map(Number);
	return goals.every((g, i) => g > (goals[i - 1] ?? 0)) ? goals : null;
}
