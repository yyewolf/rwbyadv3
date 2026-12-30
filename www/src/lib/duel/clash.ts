import type { ClashType } from './types';

/** What each type beats: the table of internal/duel/rules.go. */
const BEATS: Partial<Record<ClashType, ClashType>> = {
	dash: 'ranged',
	ranged: 'melee',
	melee: 'dash'
};

const NAMES: Partial<Record<ClashType, string>> = {
	melee: 'Melee',
	ranged: 'Ranged',
	dash: 'Dash'
};

export const beaten = (kind: ClashType): ClashType | undefined => BEATS[kind];
export const clashName = (kind: ClashType): string => NAMES[kind] ?? '';
