// The Dust panel's pure helpers: the pip row and the Buff button's label.
// No DOM and no calls, so the panel keeps its arithmetic where the tests
// can pin it, like the Forge's own helpers in forge.ts.

import type { ForgeState } from './api';

/** One boolean per buff slot up to the cap: true where a buff is lit. */
export function pips(buffs: number, max: number): boolean[] {
	return Array.from({ length: Math.max(0, max) }, (_, i) => i < buffs);
}

/** The Buff button: its price while the player can afford it, "Fully
 * buffed" at the cap, and the missing amount when the balance is short. */
export function buffLabel(state: Pick<ForgeState, 'buffCost' | 'dust'>): {
	text: string;
	disabled: boolean;
} {
	if (state.buffCost == null) return { text: 'Fully buffed', disabled: true };
	if (state.dust < state.buffCost) {
		return { text: `Need ${state.buffCost - state.dust} more ✨`, disabled: true };
	}
	return { text: `Buff (${state.buffCost} ✨)`, disabled: false };
}
