// The game a /dungeons, duel, arena or /upgrade launch of this Activity
// instance opens. The Activity's own API answers plain JSON, behind the
// session.
export type GameLaunch = { kind: 'dungeon' | 'duel' | 'arena' | 'upgrade'; id: string };

/** The game the launch of this instance opens, once; null when none is pending. */
export async function takeGameLaunch(
	session: string,
	instance: string
): Promise<GameLaunch | null> {
	const q = new URLSearchParams({ instance });
	try {
		const res = await fetch(`/apis/activity/launch?${q}`, {
			headers: { Authorization: `Bearer ${session}` }
		});
		if (!res.ok) return null;
		const body = (await res.json()) as { launch: GameLaunch | null };
		return body.launch ?? null;
	} catch {
		return null;
	}
}

/** The view a game launch opens, given the arena state: null when the
 * launched game is no longer there, so the usual order decides. A duel
 * opens by id, as a fighter or a spectator, and shows its own end; an
 * upgrade launch opens the Forge on its card. */
export function launchView(
	launch: GameLaunch | null,
	state: { arena: { id: string } | null; dungeon: { id: string } | null }
): 'dungeon' | 'duel' | 'arena' | 'upgrade' | null {
	if (!launch) return null;
	switch (launch.kind) {
		case 'duel':
			return 'duel';
		case 'dungeon':
			return state.dungeon?.id === launch.id ? 'dungeon' : null;
		case 'arena':
			return state.arena?.id === launch.id ? 'arena' : null;
		case 'upgrade':
			return 'upgrade';
	}
	return null;
}

/** Where the Activity opens on its first load: the launched game, else the
 * player's own duel (someone is waiting on their turn), else Home. A running
 * arena, dungeon run or channel duel without a launch shows on Home instead
 * of taking the screen. */
export function landingView(
	launch: GameLaunch | null,
	state: {
		arena: { id: string } | null;
		dungeon: { id: string } | null;
		duel: { id: string } | null;
	}
): 'dungeon' | 'duel' | 'arena' | 'upgrade' | 'home' {
	const launched = launchView(launch, state);
	if (launched) return launched;
	if (state.duel) return 'duel';
	return 'home';
}
