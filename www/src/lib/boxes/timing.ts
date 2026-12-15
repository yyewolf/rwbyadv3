// Timings the boxes views share: the reveal timeline, when the rarity accent
// rides the jingle, and the batch flip spacing.

/** The reveal timeline: the card lands and the jingle starts at 1.4 s, done at 2.0 s. */
export const CARD_AT_MS = 1400;
export const DONE_AT_MS = 2000;

/** The accent plays on the jingle's final B♭ chord, 1.42 s into it: 20 steps
 * of 0.07 s after its first note, measured in the rendered jingle. */
export const ACCENT_AFTER_JINGLE_S = 1.42;

/** A batch's cards flip 180 ms apart. */
export const FLIP_STEP_MS = 180;

/** Flip start times for n cards, in draw order, evenly spaced. */
export function flipDelays(n: number): number[] {
	return Array.from({ length: n }, (_, i) => i * FLIP_STEP_MS);
}
