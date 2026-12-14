// Shapes of /apis/boxes (web/boxes/shelf.go and open.go).
import type { BadgeView } from '../badges';

/** One row of the shelf: a tier, the held set boxes, or the card boxes. */
export type ShelfRow = {
	/** What the row opens: "classic", "rare", "special", "set:<set id>" or "card". */
	kind: string;
	/** The box tier the row opens on: a set or card box is a special box. */
	tier: string;
	label: string;
	count: number;
};

/** A card whose newness boost is running: it is harder to pull for now. */
export type Banner = {
	cardType: string;
	name: string;
};

export type Shelf = {
	rows: ShelfRow[];
	/** The classic and rare boxes a bulk open can take. */
	bulkCount: number;
	freeSlots: number;
	banners: Banner[];
};

/** One card an open produced. */
export type OpenedCard = {
	id: string;
	cardType: string;
	name: string;
	rarity: number;
	iv: number;
};

/** What an open run produced: the cards in opening order, plus how many
 * boxes of the bulk set the backpack could not take, and the badges the
 * run newly earned. */
export type Opened = {
	cards: OpenedCard[];
	left: number;
	newBadges: BadgeView[];
};
