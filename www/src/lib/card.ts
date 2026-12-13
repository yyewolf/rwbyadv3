import { tierName, tierToken } from '@rwby/design-core';

export type Card = {
	id: string;
	card_type: string;
	level: number;
	rarity: number | undefined;
	individual_value: number;
	edges: {
		type: CardType;
	};
};

export type CardType = {
	name: string;
	categories: string[];
};

export function getCardIconUri(cardType: string): string {
	return `/cdn/cards/${cardType}/icon.webp`;
}

// Rarity colors and names come from the design system (design/core), the single
// source of truth for the game's embed colors (same tier order 0–5 as the Go side).
export function rarityToColor(rarity: number | undefined): string {
	return `var(${tierToken(rarity ?? 0)})`;
}

export function getCardRarityName(rarity: number | undefined): string {
	return tierName(rarity ?? 0);
}
