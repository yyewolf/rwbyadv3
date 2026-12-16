// The tutorial: a few steps shown one at a time in a corner, each one done
// when the player does what it says. It never stops the fight: the game is
// live for everyone else in it. Finished or skipped, it stays away for that
// screen until the ? button brings it back.

export type Act = 'move' | 'attack' | 'target' | 'roll' | 'semblance';
export type Screen = 'arena' | 'dungeon';
export type Device = 'keys' | 'touch';

export type Step = { act: Act; text: string };

const KEY = (screen: Screen) => `rwby.coach.${screen}.v1`;

export function steps(screen: Screen, device: Device): Step[] {
	const target = screen === 'dungeon' ? 'the nearest Grimm' : 'the boss';
	if (device === 'touch') {
		return [
			{ act: 'move', text: 'Drag your left thumb anywhere on the left to move.' },
			{
				act: 'attack',
				text: `Tap the big button, or anywhere on the right, to attack. Skills aim at ${target}.`
			},
			{
				act: 'roll',
				text: 'Roll to dodge. Push the stick to roll that way, or let go and you roll out of danger.'
			},
			{
				act: 'semblance',
				text: 'Hits fill your Semblance. When its button glows, tap it.'
			}
		];
	}
	const list: Step[] = [
		{ act: 'move', text: 'Move with WASD (ZQSD) or the arrows.' },
		{
			act: 'attack',
			text: `Attack with J, K, L and I: they aim at ${target}. Or aim with the mouse and click.`
		}
	];
	if (screen === 'dungeon') {
		list.push({
			act: 'target',
			text: 'Tab switches to the next Grimm. The arrow marks your target.'
		});
	}
	list.push(
		{
			act: 'roll',
			text: 'Space rolls the way you move, or out of danger when you stand still. Dashes follow your keys too.'
		},
		{ act: 'semblance', text: 'Hits fill your Semblance. When it glows, press R.' }
	);
	return list;
}

/** Touch screens get thumb instructions; everything else the keyboard. */
export function guessDevice(): Device {
	try {
		return matchMedia('(pointer: coarse)').matches ? 'touch' : 'keys';
	} catch {
		return 'keys';
	}
}

export class Coach {
	/** The step on screen, or -1 when the tutorial is away. */
	at = $state(-1);
	device = $state<Device>('keys');
	list = $derived.by(() => steps(this.screen, this.device));
	current = $derived.by(() => (this.at >= 0 ? (this.list[this.at] ?? null) : null));

	constructor(private screen: Screen) {
		this.device = guessDevice();
		if (!this.seen()) this.at = 0;
	}

	/** The player did something: the step asking for it is done. */
	did(act: Act): void {
		if (this.current?.act !== act) return;
		this.next();
	}

	next(): void {
		if (this.at + 1 >= this.list.length) this.finish();
		else this.at++;
	}

	finish(): void {
		this.at = -1;
		try {
			localStorage.setItem(KEY(this.screen), '1');
		} catch {
			// Blocked storage: the tutorial shows again next visit.
		}
	}

	replay(): void {
		this.device = guessDevice();
		this.at = 0;
	}

	private seen(): boolean {
		try {
			return localStorage.getItem(KEY(this.screen)) === '1';
		} catch {
			return false;
		}
	}
}
