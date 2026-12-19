import { tierName } from '@rwby/design-core';
import { formatEV } from './api.js';

/**
 * One recorded event, the shape every event list shares — the wire shape of
 * `eventItem` in web/admin/monitoring/handler.go. Absent ids and refs come
 * through as "" and the data as the jsonb object it is.
 */
export type EventItem = {
	id: string;
	at: string;
	kind: string;
	source: string;
	playerId: string;
	otherPlayerId: string;
	cardId: string;
	liensDelta: number;
	dustDelta: number;
	refId: string;
	data: Record<string, unknown>;
};

/**
 * The event kinds the ledger writes, in internal/ledger/kinds.go's order,
 * so the events filter offers them all and lists them the way the API
 * documents them.
 */
export const EVENT_KINDS: readonly string[] = [
	'liens.change',
	'liens.escrow',
	'dust.change',
	'liens.opening',
	'dust.opening',
	'card.buffed',
	'card.created',
	'card.moved',
	'card.released',
	'card.upgraded',
	'box.given',
	'box.opened',
	'listing.created',
	'listing.sold',
	'auction.won',
	'trade.accepted',
	'player.joined',
	'player.levelup',
	'badge.granted',
	'daily.claimed',
	'admin.give_liens',
	'admin.give_dust',
	'admin.give_box',
	'admin.other'
];

const LIEN = 'Ⱡ';

/** One delta as display text: a positive number wears its +, negatives their minus. */
function delta(n: number, unit: string): string {
	return `${n > 0 ? '+' : ''}${n} ${unit}`;
}

/** One card count, pluralised. */
function cards(n: number): string {
	return `${n} ${n === 1 ? 'card' : 'cards'}`;
}

/** One data field read back as a number, 0 when it is not one. */
function num(data: Record<string, unknown>, key: string): number {
	const v = data[key];
	return typeof v === 'number' ? v : Number(v) || 0;
}

/** One data field read back as text, "" when it is not one. */
function str(data: Record<string, unknown>, key: string): string {
	const v = data[key];
	return typeof v === 'string' ? v : v == null ? '' : String(v);
}

/**
 * One event as the one-line description the event tables show: what
 * happened, in the units it happened in, ending with the feature it came
 * from. The grammar per kind follows internal/ledger/kinds.go's data
 * shapes; an unknown kind falls back to the kind itself, so a new kind the
 * frontend has not met yet still reads honestly.
 */
export function formatEvent(e: EventItem): string {
	let text: string;
	// card.moved's own parenthetical already says how it moved — the source
	// (trade, market, auction) would repeat it — so it keeps no suffix.
	let suffix = e.source;
	switch (e.kind) {
		case 'liens.change':
			text = delta(e.liensDelta, LIEN);
			break;
		case 'dust.change':
			text = delta(e.dustDelta, 'dust');
			break;
		case 'liens.escrow':
			text = `escrow ${delta(num(e.data, 'wallet'), LIEN)}`;
			break;
		case 'liens.opening':
			text = `opening balance ${delta(e.liensDelta, LIEN)}`;
			break;
		case 'dust.opening':
			text = `opening balance ${delta(e.dustDelta, 'dust')}`;
			break;
		case 'card.buffed': {
			const before = num(e.data, 'buffs_before');
			const after = num(e.data, 'buffs_after');
			text = `buffed a card ${before} → ${after} for ${num(e.data, 'price')} ✨`;
			break;
		}
		case 'card.created':
			text = `card created (${tierName(num(e.data, 'rarity'))}, iv ${Math.round(num(e.data, 'iv'))}%)`;
			break;
		case 'card.moved': {
			const from = e.otherPlayerId || str(e.data, 'from');
			text = from
				? `card moved (${str(e.data, 'how')}) from ${from}`
				: `card moved (${str(e.data, 'how')})`;
			suffix = '';
			break;
		}
		case 'card.released': {
			const payout = num(e.data, 'payout');
			text = payout !== 0 ? `card released for ${payout} ${LIEN}` : 'card released';
			break;
		}
		case 'card.upgraded': {
			const before = formatEV(num(e.data, 'ev_before'));
			const after = formatEV(num(e.data, 'ev_after'));
			text = `upgrade ${before === after ? 'missed' : 'banked'} (ev ${before} → ${after})`;
			break;
		}
		case 'box.given': {
			const box = str(e.data, 'box');
			text = box ? `box given (${box})` : 'box given';
			break;
		}
		case 'box.opened': {
			const box = str(e.data, 'box');
			const n = Array.isArray(e.data.contents) ? e.data.contents.length : 0;
			text = box ? `box opened (${box}, ${cards(n)})` : `box opened (${cards(n)})`;
			break;
		}
		case 'listing.created':
			text = `listing created for ${num(e.data, 'price')} ${LIEN}`;
			break;
		case 'listing.sold': {
			const price = num(e.data, 'price');
			const fee = num(e.data, 'fee');
			text =
				fee !== 0
					? `listing sold for ${price} ${LIEN} (fee ${fee})`
					: `listing sold for ${price} ${LIEN}`;
			break;
		}
		case 'auction.won':
			text = `auction won for ${num(e.data, 'price')} ${LIEN}`;
			break;
		case 'trade.accepted': {
			const sent = Array.isArray(e.data.sent) ? e.data.sent.length : 0;
			const got = Array.isArray(e.data.got) ? e.data.got.length : 0;
			// data.liens is the liens that side GAVE (internal/ledger/kinds.go),
			// not what it received — read as "gave", never as a credit.
			const liens = num(e.data, 'liens');
			const parts = [`sent ${cards(sent)}`, `got ${cards(got)}`];
			if (liens !== 0) parts.push(`gave ${liens} ${LIEN}`);
			text = `trade accepted (${parts.join(' · ')})`;
			break;
		}
		case 'player.joined':
			text = 'player joined';
			break;
		case 'player.levelup':
			text = `level up (${num(e.data, 'from')} → ${num(e.data, 'to')})`;
			break;
		case 'badge.granted': {
			const badge = str(e.data, 'badge');
			text = badge ? `badge granted (${badge})` : 'badge granted';
			break;
		}
		case 'daily.claimed': {
			const streak = num(e.data, 'streak');
			text = streak !== 0 ? `daily claimed (streak ${streak})` : 'daily claimed';
			break;
		}
		case 'admin.give_liens':
			text = `admin gave ${num(e.data, 'amount')} ${LIEN}`;
			break;
		case 'admin.give_dust':
			text = `admin gave ${num(e.data, 'amount')} dust`;
			break;
		case 'admin.give_box': {
			const box = str(e.data, 'box');
			text = box ? `admin gave box (${box})` : 'admin gave a box';
			break;
		}
		case 'admin.other': {
			const what = str(e.data, 'what');
			text = what ? `admin action ${what}` : 'admin action';
			break;
		}
		default:
			text = e.kind;
	}
	return suffix ? `${text} · ${suffix}` : text;
}

const WHEN = new Intl.DateTimeFormat('en-US', {
	month: 'short',
	day: 'numeric',
	hour: '2-digit',
	minute: '2-digit',
	hour12: false
});

/** One event's moment as the compact wall-clock text a table cell shows. */
export function fmtWhen(at: string): string {
	const d = new Date(at);
	return Number.isNaN(d.getTime()) ? at : WHEN.format(d);
}

/** One event's full moment, for the hover title a cell cannot fit. */
export function fmtWhenFull(at: string): string {
	const d = new Date(at);
	return Number.isNaN(d.getTime()) ? at : d.toLocaleString('en-US', { hour12: false });
}
