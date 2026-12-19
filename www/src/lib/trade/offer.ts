// Pure helpers of the trade screens: what an offer allows, how a draft is
// built and checked, where the Activity lands.
import type { Action, Draft, Inbox, Intent, OfferView } from './types';

export const MAX_CARDS = 25;

/** The actions the viewer may take: the server's, and only while the offer is open. */
export function offerActions(o: OfferView): Action[] {
	return o.status === 'pending' ? o.actions : [];
}

/** The selection with id added, or removed when it is in; a full one stays as it is. */
export function toggleCard(sel: string[], id: string, max = MAX_CARDS): string[] {
	if (sel.includes(id)) return sel.filter((s) => s !== id);
	if (sel.length >= max) return sel;
	return [...sel, id];
}

/** Why the draft cannot be sent, or null when it can. */
export function validateDraft(d: Draft, myLiens: number): string | null {
	const liens = [d.giveLiens, d.getLiens];
	if (liens.some((n) => !Number.isFinite(n) || n < 0)) return "Liens can't be negative.";
	if (d.give.length + d.get.length + d.giveLiens + d.getLiens === 0) {
		return 'Add something to the offer.';
	}
	if (d.giveLiens > myLiens) return "You don't have that many Liens.";
	return null;
}

/** A counter starts from the offer as the viewer sees it, ready to edit. */
export function counterDraft(o: OfferView): Draft {
	return {
		give: o.give.map((c) => c.id),
		get: o.get.map((c) => c.id),
		giveLiens: o.giveLiens,
		getLiens: o.getLiens
	};
}

/** The trades view to open for an intent; a trade wins over a target. */
export function landingTarget(
	intent: Intent | null
): { view: 'trades'; tradeId?: string; targetId?: string; targetName?: string } | null {
	if (!intent) return null;
	if (intent.tradeId) return { view: 'trades', tradeId: intent.tradeId };
	if (intent.targetId)
		return { view: 'trades', targetId: intent.targetId, targetName: intent.targetName };
	if (intent.inbox) return { view: 'trades' };
	return null;
}

/** "6d", "5h", "12m": how long until an offer expires, "expired" once past. */
export function expiresIn(iso: string, now = Date.now()): string {
	const ms = new Date(iso).getTime() - now;
	if (!(ms > 0)) return 'expired';
	const m = Math.floor(ms / 60000);
	if (m < 60) return `${Math.max(m, 1)}m`;
	const h = Math.floor(m / 60);
	if (h < 24) return `${h}h`;
	return `${Math.floor(h / 24)}d`;
}

export function cardName(c: { card_type: string; edges?: { type?: { name: string } } }): string {
	return c.edges?.type?.name ?? c.card_type;
}

/**
 * What moved between two inbox loads, one quiet line per change, capped at
 * three. Only the other side's moves speak: your own answers, and offers you
 * cancelled, never announce themselves.
 */
export function inboxChangeLines(before: Inbox, after: Inbox): string[] {
	const seen = new Map<string, OfferView>();
	for (const o of [...before.received, ...before.sent, ...before.history]) seen.set(o.id, o);
	const now = new Map<string, OfferView>();
	for (const o of [...after.received, ...after.sent, ...after.history]) now.set(o.id, o);

	const lines: string[] = [];
	for (const o of after.received) {
		if (o.status === 'pending' && !seen.has(o.id)) lines.push(`New offer from ${o.other.name}.`);
	}
	for (const [id, was] of seen) {
		const o = now.get(id);
		if (!o || o.status === was.status) continue;
		const who = o.other.name;
		if (o.you === 'sender') {
			if (o.status === 'accepted') lines.push(`${who} accepted your offer.`);
			else if (o.status === 'declined') lines.push(`${who} declined your offer.`);
			else if (o.status === 'countered') lines.push(`${who} countered your offer.`);
			else if (o.status === 'failed') lines.push(`Your offer to ${who} failed.`);
			else if (o.status === 'expired') lines.push(`Your offer to ${who} expired.`);
		} else if (o.status === 'cancelled') lines.push(`${who} took their offer back.`);
		else if (o.status === 'expired') lines.push(`${who}'s offer expired.`);
		else if (o.status === 'failed') lines.push(`${who}'s offer failed.`);
	}
	return lines.slice(0, 3);
}
