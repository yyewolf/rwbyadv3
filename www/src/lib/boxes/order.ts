// Pure helpers of the boxes view: how opened cards are ordered, which sound
// a rarity earns, and the color of a box.
import type { SoundId } from '../sound';
import type { OpenedCard } from './types';

/** Rarity desc, then IV desc; stable for equal cards, and never mutates. */
export function sortByRarity(cards: OpenedCard[]): OpenedCard[] {
	return [...cards].sort((a, b) => b.rarity - a.rarity || b.iv - a.iv);
}

/** The best card of an open run: the first of the rarity sort. */
export function bestOf(cards: OpenedCard[]): OpenedCard | undefined {
	return sortByRarity(cards)[0];
}

/** The rarity accent a pull earns, played on the jingle's final chord; Common
 * and Uncommon get none, so nothing sounds before a card deserves it. */
export function accentFor(rarity: number): SoundId | null {
	switch (rarity) {
		case 2:
			return 'accent-rare';
		case 3:
			return 'accent-very-rare';
		case 4:
			return 'accent-legendary';
		case 5:
			return 'accent-collector';
		default:
			return null;
	}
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
