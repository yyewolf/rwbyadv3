// The Forge's first-time tutorial: the four steps and the seen flag. Plain
// functions over localStorage only, so the spec copy and the key stay pinned
// by tests; the overlay that renders them lives in ForgeCoach.svelte.

export const COACH_KEY = 'rwby.coach.forge.v1';

/** The tutorial, verbatim from the spec. */
export function forgeSteps(): string[] {
	return [
		'EV is extra Value you forge into a card, up to +15. It can push a card past 100%.',
		'Pay the entry fee, then Push. Each hit adds EV to your pile — less the stronger the card already is.',
		'Every push is riskier than the last. Miss, and the pile and the fee are gone.',
		'Bank to keep the pile. Stronger cards cost more to forge.'
	];
}

/** True once this device has seen the tutorial; blocked storage counts as never seen. */
export function seen(): boolean {
	try {
		return localStorage.getItem(COACH_KEY) === '1';
	} catch {
		return false;
	}
}

/** Marks the tutorial seen; blocked storage is swallowed — it shows again next visit. */
export function markSeen(): void {
	try {
		localStorage.setItem(COACH_KEY, '1');
	} catch {
		// Blocked storage: nothing to remember.
	}
}
