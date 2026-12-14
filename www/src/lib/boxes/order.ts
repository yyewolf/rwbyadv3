// Pure helpers of the boxes view: how opened cards are ordered, how long
// their reveal plays, where the batch grid pauses and the color of a box.
import type { OpenedCard } from './types';

/** Rarity desc, then IV desc; stable for equal cards, and never mutates. */
export function sortByRarity(cards: OpenedCard[]): OpenedCard[] {
	return [...cards].sort((a, b) => b.rarity - a.rarity || b.iv - a.iv);
}

/** The reveal a pull plays: Common and Uncommon a short one, Rare or better
 * the full build-up. */
export function revealLength(rarity: number): 'short' | 'full' {
	return rarity >= 2 ? 'full' : 'short';
}

/** Whether the batch grid pauses briefly on this pull: Rare or better. */
export function pauses(rarity: number): boolean {
	return rarity >= 2;
}

/** The rarity a box draws its color from: classic = Common, rare = Rare,
 * special = Very Rare, and a set box (a special) = Legendary. */
export function tierRarity(tier: string): number {
	switch (tier) {
		case 'rare':
			return 2;
		case 'special':
			return 3;
		default:
			return 0;
	}
}
