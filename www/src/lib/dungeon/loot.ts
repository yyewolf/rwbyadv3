// Pure helpers behind the dungeon's HUD loot bar, the end screen's loot
// table and the floating signs over pickups. The canvas and the Svelte HUD
// both render what these describe; they are kept pure so vitest can pin the
// copy, including the Dust crystal's.

import { formatLienCompact } from '@rwby/design-core';
import type { DungeonEnd, Loot, PickupSnap } from './types';

/** A loot box kind's readable name: classic_grimm → classic grimm. */
export function boxLabel(kind: string): string {
	return kind.replaceAll('_', ' ');
}

/** A pickup id that names one of Ambrosius's offers: r<room>-o<n>. */
export function isOfferId(id: string): boolean {
	const i = id.indexOf('-');
	return i > 0 && id[i + 1] === 'o';
}

/**
 * The floating sign over a pickup, or null when it shows none. Offers are
 * signed with what they hold; a Dust crystal with ✨ N; the other pickups
 * speak for themselves.
 */
export function pickupLabel(pk: PickupSnap): string | null {
	if (isOfferId(pk.id)) {
		if (pk.k === 'liens') return formatLienCompact(pk.n);
		const box = pk.k.startsWith('box:') ? pk.k.slice(4) : pk.k;
		const name = box.charAt(0).toUpperCase() + box.slice(1);
		return pk.n > 1 ? `${pk.n}× ${name} boxes` : `${name} box`;
	}
	if (pk.k === 'dust') return `✨ ${pk.n}`;
	return null;
}

/** Adds a taken pickup into the HUD's loot tally; the take itself is the server's. */
export function addTaken(loot: Loot, pk: PickupSnap): void {
	if (pk.k === 'liens') {
		loot.liens += pk.n;
	} else if (pk.k === 'dust') {
		loot.dust += pk.n;
	} else if (pk.k.startsWith('box:')) {
		const kind = pk.k.slice(4);
		loot.boxes[kind] = (loot.boxes[kind] ?? 0) + pk.n;
	}
}

export type EndRow = {
	/** The row's left cell; a Dust line carries its whole phrase here. */
	label: string;
	/** The right cell: the amount, or null when the label says it all. */
	n: number | null;
	liens?: boolean;
	dust?: boolean;
};

/**
 * The end screen's loot rows in banner order: Liens, then the crystal, then
 * the boxes. A won run shows the Dust it kept as ✨ N Dust; a lost one says
 * the crystal was lost, with what was taken beside it. Boxes that paid
 * nothing (a lone one halved) are left out.
 */
export function endRows(m: DungeonEnd): EndRow[] {
	const rows: EndRow[] = [{ label: 'Ⱡ Liens', n: m.liens, liens: true }];
	if (m.won) {
		if (m.dust > 0) rows.push({ label: `✨ ${m.dust} Dust`, n: null, dust: true });
	} else if (m.dustLost > 0) {
		rows.push({ label: 'Dust crystal lost', n: m.dustLost, dust: true });
	}
	for (const [kind, n] of Object.entries(m.boxes)) {
		if (n > 0) rows.push({ label: `× ${boxLabel(kind)} box`, n });
	}
	return rows;
}
