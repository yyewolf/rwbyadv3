import { tierName, tierToken } from '@rwby/design-core';

export type Card = {
	id: string;
	card_type: string;
	level: number;
	rarity: number | undefined;
	individual_value: number;
	effort_value?: number;
	edges: {
		type: CardType;
	};
};

export type CardType = {
	name: string;
	categories: string[];
	/** Who made the card, keyed by credit kind ('author', 'image_author', ...). */
	credits?: Record<string, string>;
};

export function getCardIconUri(cardType: string): string {
	return `/cdn/cards/${cardType}/icon.webp`;
}

/** The IV rounded to one decimal at most, so stat rows stay short. */
export function formatIv(value: number | undefined | null): number {
	return Math.round((value ?? 0) * 10) / 10;
}

// Rarity colors and names come from the design system (design/core), the single
// source of truth for the game's embed colors (same tier order 0–5 as the Go side).
export function rarityToColor(rarity: number | undefined): string {
	return `var(${tierToken(rarity ?? 0)})`;
}

export function getCardRarityName(rarity: number | undefined): string {
	return tierName(rarity ?? 0);
}
