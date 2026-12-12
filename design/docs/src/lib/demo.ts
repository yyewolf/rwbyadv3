// Demo content for the docs, using the game's own v1 artwork (static/art).

export const ART = {
	ruby: '/art/cards/ruby-rose.webp',
	weiss: '/art/cards/weiss-schnee.webp',
	blake: '/art/cards/blake-belladonna.webp',
	yang: '/art/cards/yang-xiao-long.webp',
	pyrrha: '/art/cards/pyrrha-nikos.webp',
	qrow: '/art/cards/qrow-branwen.webp',
	jaune: '/art/cards/jaune-arc.webp',
	penny: '/art/cards/penny-polendina.webp',
	beowolf: '/art/cards/beowolf.webp',
	nevermore: '/art/cards/nevermore.webp',
	queenLancer: '/art/cards/queen-lancer.webp'
} as const;

/** Character art for a tier index, so tier-by-tier showcases get real faces. */
export const TIER_ART = [ART.jaune, ART.penny, ART.blake, ART.weiss, ART.ruby, ART.yang];
export const GRIMM_TIER_ART = [
	ART.beowolf,
	ART.nevermore,
	ART.queenLancer,
	ART.beowolf,
	ART.nevermore,
	ART.queenLancer
];

const TILE: Record<string, string | null> = {
	W: '/art/tiles/wall.png',
	'.': '/art/tiles/empty.png',
	C: '/art/tiles/char.png',
	$: '/art/tiles/money.png',
	H: '/art/tiles/heal.png',
	L: '/art/tiles/lootbox.png',
	G: '/art/tiles/grimmbox.png',
	M: '/art/tiles/minion0.png',
	N: '/art/tiles/minion1.png',
	D: '/art/tiles/door.png',
	S: '/art/tiles/swords.png',
	Z: '/art/tiles/zwei.png',
	'?': null
};

/**
 * Parses a dungeon map drawn as rows of characters into TileGrid props.
 * `?` is fog, `C` marks the player and becomes `current`.
 */
export function dungeon(rows: string[]): {
	cols: number;
	rows: number;
	tiles: (string | null)[];
	current: number;
} {
	const cells = rows.flatMap((row) => [...row]);
	return {
		cols: rows[0].length,
		rows: rows.length,
		tiles: cells.map((c) => TILE[c] ?? null),
		current: cells.indexOf('C')
	};
}

export const EMERALD_FOREST = dungeon([
	'WWWWW??',
	'WC.$W??',
	'W.M.D.?',
	'WHWLWN?'
]);

export const FOREVER_FALL = dungeon([
	'WWWWWWW',
	'W.$.G.W',
	'WC.W.SW',
	'WWDW???'
]);
