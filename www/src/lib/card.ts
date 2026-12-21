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

// Card art URLs carry the art's version (Go: cards.ArtVersion, keep in step). The CDN once let clients keep card
// images for a year under the same URL, so the renewed art only reaches them
// under a new one; bump this when every client must drop its copy at once.
const ART_VERSION = 2;

export function getCardIconUri(cardType: string): string {
	return `/cdn/cards/${cardType}/icon.webp?v=${ART_VERSION}`;
}

/** The card's full size art (512px cutout), for panels and reveals. */
export function getCardArtUri(cardType: string): string {
	return `/cdn/cards/${cardType}/battle.png?v=${ART_VERSION}`;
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
