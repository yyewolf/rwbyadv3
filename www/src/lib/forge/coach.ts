// The Forge's first-time tutorial: the four steps and the seen flag. Plain
// functions over localStorage only, so the spec copy and the key stay pinned
// by tests; the overlay that renders them lives in ForgeCoach.svelte.

export const COACH_KEY = 'rwby.coach.forge.v1';

/** The tutorial steps. */
export function forgeSteps(): string[] {
	return [
		'EV adds Value to a card, up to +15, even past 100%.',
		'Pay the fee, then Push. Each hit adds EV to your pile.',
		'Each push is riskier. Miss and you lose the pile.',
		'Bank to keep it. The more EV a card has, the less it gains and the more it costs.'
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

/** Marks the tutorial seen; with blocked storage it shows again next visit. */
export function markSeen(): void {
	try {
		localStorage.setItem(COACH_KEY, '1');
	} catch {
		// Blocked storage: nothing to remember.
	}
}
