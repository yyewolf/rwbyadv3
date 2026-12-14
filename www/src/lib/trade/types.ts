// Shapes of /apis/trades (web/trades/*.go). An OfferView is framed from the
// viewer's side: give is what they hand over, get is what they receive.
import type { Card } from '../card';
import type { BadgeView } from '../badges';

export type TradeStatus =
	'pending' | 'accepted' | 'declined' | 'cancelled' | 'expired' | 'countered' | 'failed';

export type Action = 'accept' | 'decline' | 'cancel' | 'counter';

export type OfferPlayer = { id: string; name: string };

/** A card as the offers show it: the site's card plus its card type's name. */
export type TradeCard = Card & { available?: boolean; inOtherOffer?: boolean };

export type OfferView = {
	id: string;
	status: TradeStatus;
	expiresAt: string;
	failReason?: string;
	you: 'sender' | 'receiver';
	other: OfferPlayer;
	give: TradeCard[];
	get: TradeCard[];
	giveLiens: number;
	getLiens: number;
	actions: Action[];
	/** Badges the viewer newly earned, set only by the accept answer. */
	newBadges?: BadgeView[];
};

export type Inbox = {
	received: OfferView[];
	sent: OfferView[];
	history: OfferView[];
	/** The viewer's spendable Liens. */
	liens: number;
};

/** Where the Activity should land; GET /apis/trades/intent consumes it. */
export type Intent = { targetId?: string; targetName?: string; tradeId?: string; inbox?: true };

/** An offer being built: the card ids and Liens of each side. */
export type Draft = { give: string[]; get: string[]; giveLiens: number; getLiens: number };

/** What the picker lists: a card with its trade state. */
export type PickerCard = Card & { available: boolean; inOtherOffer: boolean };
