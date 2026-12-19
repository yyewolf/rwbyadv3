// Every sound id the game plays, and the group each view loads. The ids match
// the rendered set in media/sfx/index.json (see tools/sfx/).

export type Group = 'boxes' | 'ui' | 'combat' | 'dungeon' | 'music';

export const IDS = {
	boxes: [
		'pack-open',
		'paper-rustle',
		'card-place',
		'card-flick',
		'jingle',
		'accent-rare',
		'accent-very-rare',
		'accent-legendary',
		'accent-collector'
	],
	ui: ['click', 'card-flip'],
	combat: [
		'slash',
		'hit',
		'hurt',
		'roll',
		'sem',
		'heal',
		'down',
		'boom',
		'clash',
		'snarl',
		'grimm-death',
		'boss-enter',
		'coins',
		'chips',
		'victory',
		'defeat'
	],
	dungeon: ['fire-loop', 'step', 'door', 'latch', 'creak', 'ambrosius'],
	music: ['dungeon-music', 'arena-music']
} as const satisfies Record<Group, readonly string[]>;

export type SoundId = (typeof IDS)[Group][number];

// Voice limits keep a 60 fps event stream from machine-gunning: at most 4 live
// voices of one id and 40 ms between starts. A few ids need less: snarls pile
// up with telegraphs, and the jingle and a boss entering must never overlap
// themselves.
type Limits = { voices: number; gapMs: number };

const DEFAULT_LIMITS: Limits = { voices: 4, gapMs: 40 };

const OVERRIDES: Partial<Record<SoundId, Limits>> = {
	snarl: { voices: 2, gapMs: 300 },
	'boss-enter': { voices: 1, gapMs: 40 },
	jingle: { voices: 1, gapMs: 40 },
	// A batch schedules every flip's flick up front, ~180 ms apart: they all count as live.
	'card-flick': { voices: 12, gapMs: 40 }
};

export function limitsOf(id: string): Limits {
	return OVERRIDES[id as SoundId] ?? DEFAULT_LIMITS;
}
