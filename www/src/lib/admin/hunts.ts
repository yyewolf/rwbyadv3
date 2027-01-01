import type { Hunt } from '../hunt/hunt.js';
import { get, post } from '../request';
import type { Response } from '../types';
import type { Done } from './grants.js';

/** One hunt as the panel lists it. */
export type HuntItem = Hunt & {
	id: string;
	homeGuildId: string;
	startsAt: string;
	voteEndsAt: string;
	huntEndsAt: string;
	goals: number[];
	reached: number;
};

/** GET /apis/admin/hunts: the last hunts, newest first, and what a new one can hold. */
export type HuntsPage = {
	hunts: HuntItem[];
	/** The teams with no card in the boxes yet. */
	teams: { name: string; cards: string[] }[];
	/** How many servers hear of a hunt. */
	servers: number;
};

export type HuntPlan = {
	name: string;
	homeGuildId: string;
	teams: string[];
	goals: number[];
	/** Now when left out. */
	startsAt?: string;
	voteHours: number;
	huntHours: number;
};

const BASE = '/apis/admin/hunts';
const quiet = { notifyOnError: false };

export function getHunts(): Promise<Response<HuntsPage>> {
	return get<HuntsPage>(BASE, quiet);
}

export function createHunt(plan: HuntPlan): Promise<Done> {
	return post(BASE, plan, quiet);
}

export function setHuntGoals(id: string, goals: number[]): Promise<Done> {
	return post(`${BASE}/${id}/goals`, { goals }, quiet);
}

/** Ends the current phase now, or calls the hunt off. */
export function endHunt(id: string, how: 'skip' | 'cancel'): Promise<Done> {
	return post(`${BASE}/${id}/${how}`, undefined, quiet);
}
