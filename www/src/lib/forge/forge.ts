// The Forge's pure helpers: the auto-bank countdown, the labels and the
// sounds each server answer plays. No DOM and no calls, so the screen keeps
// its arithmetic where the tests can pin it.

import type { SoundId } from '../sound';
import type { Stats } from './api';

/** What one interaction did, as the endpoints name it: a push is hit, miss,
 * capped (a hit that filled the card and auto-banked) or expired (the idle
 * session banked itself); a bank is the button. */
export type SoundStep = 'hit' | 'miss' | 'capped' | 'expired' | 'bank';

const lienFormatter = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 });

/** minutes:seconds until an idle session auto-banks, rounded up, clamped at 0:00. */
export function countdown(expiresAt: string, now: Date): string {
	const left = Math.ceil((new Date(expiresAt).getTime() - now.getTime()) / 1000);
	const total = Math.max(0, left);
	return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
}

/** The entry button: "Start · 7,200 Ⱡ". */
export function startLabel(fee: number): string {
	return `Start · ${lienFormatter.format(fee)} Ⱡ`;
}

/** An odds as a whole percent: 0.214 → "21%". */
export function oddsPct(odds: number): string {
	return `${Math.round(odds * 100)}%`;
}

/** The sounds of one answer, in order: the hammer's clash and the accent,
 * or the hurt-then-fall of a miss, or the bank's jingle. */
export function soundFor({ step, big = false }: { step: SoundStep; big?: boolean }): SoundId[] {
	switch (step) {
		case 'hit':
			return ['clash', big ? 'accent-legendary' : 'accent-rare'];
		case 'miss':
			return ['clash', 'hurt', 'down'];
		default:
			return ['jingle'];
	}
}

const STAT_LABELS: [keyof Stats, string][] = [
	['health', 'Health'],
	['damage', 'Damage'],
	['aura', 'Aura'],
	['armor', 'Armor'],
	['healing', 'Healing'],
	['speed', 'Speed']
];

/** The stats line: every stat now, or — with a banked preview — only the
 * stats the pile would change, as "Health 412 → 421". */
export function statLine(now: Stats, banked?: Stats | null): string[] {
	const lines = STAT_LABELS.map(([key, label]) =>
		banked && banked[key] !== now[key] ? `${label} ${now[key]} → ${banked[key]}` : null
	).filter((line): line is string => line !== null);
	if (banked && lines.length) return lines;
	return STAT_LABELS.map(([key, label]) => `${label} ${now[key]}`);
}
