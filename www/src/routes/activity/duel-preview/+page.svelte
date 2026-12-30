<script lang="ts">
	// Dev-only: drives the duel screen with a canned feed so it can be seen and
	// screenshotted without a bot, a database or Discord. Renders nothing in a
	// production build.
	import Duel from '../../../lib/duel/Duel.svelte';
	import type {
		DuelChoice,
		DuelFeed,
		DuelFighter,
		DuelMessage,
		DuelState,
		TurnEvent
	} from '../../../lib/duel/types';
	import type { ActivitySession } from '../../../lib/activity/discord';

	const dev = import.meta.env.DEV;

	const session = { session: 'preview', instanceId: 'preview', channelId: null } as ActivitySession;

	// ?scene=victory|defeat|draw|capped jumps straight to an end state, ?scene=grimm|grimm-fled
	// plays a canned Grimm fight; ?spectator=1 watches.
	const params = import.meta.env.DEV ? new URLSearchParams(location.search) : new URLSearchParams();
	const scene = params.get('scene') ?? '';
	const grimmScene = scene === 'grimm' || scene === 'grimm-fled';
	let spectator = $state(params.get('spectator') === '1');
	let run = $state(0);
	// Seconds to wait for a pick before the preview plays the turn itself.
	const AUTO_PICK_S = 8;

	const ev = (e: Partial<TurnEvent> & { k: string }): TurnEvent => ({
		a: 0,
		tg: 0,
		atk: '',
		st: '',
		src: '',
		txt: '',
		amt: 0,
		ad: 0,
		hd: 0,
		...e
	});

	const ruby = (hp: number, aura: number, statuses: DuelFighter['statuses'] = []): DuelFighter => ({
		name: 'Ruby Rose',
		card: 'ruby',
		rarity: 4,
		level: 42,
		hp,
		mhp: 240,
		aura,
		maxa: 100,
		statuses,
		resources: {},
		moves: [
			{ id: 'scythe_sweep', name: 'Scythe Sweep', clash: 'melee' },
			{ id: 'sniper_shot', name: 'Sniper Shot', clash: 'ranged' },
			{ id: 'petal_dash', name: 'Petal Dash', clash: 'dash' },
			{ id: 'take_cover', name: 'Take Cover', clash: 'none' },
			{ id: 'semblance', name: 'Rose Burst', clash: 'none' }
		]
	});
	const weiss = (
		hp: number,
		aura: number,
		statuses: DuelFighter['statuses'] = []
	): DuelFighter => ({
		name: 'Weiss Schnee',
		card: 'weiss-schnee',
		rarity: 3,
		level: 39,
		hp,
		mhp: 220,
		aura,
		maxa: 100,
		statuses,
		resources: { glyphs: 2 },
		moves: [
			{ id: 'glyph_shot', name: 'Glyph Shot', clash: 'ranged' },
			{ id: 'myrtenaster_thrust', name: 'Myrtenaster Thrust', clash: 'melee' },
			{ id: 'semblance', name: 'Summoning', clash: 'none' }
		]
	});

	const beowolf = (
		hp: number,
		aura: number,
		statuses: DuelFighter['statuses'] = []
	): DuelFighter => ({
		name: 'Beowolf',
		card: 'beowolf',
		rarity: 2,
		level: 40,
		hp,
		mhp: 280,
		aura,
		maxa: 90,
		statuses,
		resources: {},
		moves: [
			{ id: 'lunge', name: 'Lunge', clash: 'dash' },
			{ id: 'claws_strike', name: 'Claws Strike', clash: 'melee' },
			{ id: 'bite', name: 'Bite', clash: 'melee' },
			{ id: 'leap', name: 'Leap', clash: 'dash' }
		]
	});

	const choices = (aura: number): DuelChoice[] => [
		{
			id: 'scythe_sweep',
			name: 'Scythe Sweep',
			clash: 'melee',
			power: 48,
			cd: 0,
			cost: 0,
			legal: true,
			reason: ''
		},
		{
			id: 'sniper_shot',
			name: 'Sniper Shot',
			clash: 'ranged',
			power: 55,
			cd: 0,
			cost: 10,
			legal: true,
			reason: ''
		},
		{
			id: 'petal_dash',
			name: 'Petal Dash',
			clash: 'dash',
			power: 62,
			cd: 2,
			cost: 0,
			legal: false,
			reason: 'cooldown'
		},
		{
			id: 'take_cover',
			name: 'Take Cover',
			clash: 'none',
			power: 0,
			cd: 0,
			cost: 0,
			legal: true,
			reason: ''
		},
		{
			id: 'semblance',
			name: 'Rose Burst',
			clash: 'none',
			power: 80,
			cd: 0,
			cost: 70,
			legal: aura >= 70,
			reason: aura >= 70 ? '' : 'aura'
		}
	];

	function duelState(
		side: number,
		turn: number,
		f: [DuelFighter, DuelFighter],
		locked: [boolean, boolean] = [false, false]
	): DuelState {
		return {
			t: 'duel',
			turn,
			deadline: Date.now() + 30_000,
			status: 'active',
			side,
			fighters: f,
			locked,
			choices: side >= 0 ? choices(f[side].aura) : [],
			watching: 3,
			clashBonus: 10
		};
	}

	function grimmState(turn: number, f: [DuelFighter, DuelFighter]): DuelState {
		return {
			t: 'duel',
			turn,
			deadline: Date.now() + 120_000,
			status: 'active',
			side: 0,
			fighters: f,
			// Grimm fights never lock a side and nobody watches: the server resolves each pick at once.
			locked: [false, false],
			choices: choices(f[0].aura),
			watching: 0,
			clashBonus: 10
		};
	}

	function endFeed(side: number, winner: number): DuelFeed {
		return {
			subscribe(on: (m: DuelMessage) => void) {
				const f: [DuelFighter, DuelFighter] = [
					ruby(winner === 1 ? 0 : 118, 40),
					weiss(winner === 0 ? 0 : winner < 0 ? 0 : 76, 55)
				];
				if (winner < 0) f[0] = ruby(0, 40);
				const timers = [
					setTimeout(() => on({ t: 'welcome', v: 1, mode: 'duel', id: 'preview', side }), 0),
					setTimeout(() => on(duelState(side, 4, f, [true, true])), 50),
					setTimeout(
						() =>
							on({
								t: 'end',
								winner,
								reason: 'knockout',
								notes: scene === 'capped' ? ['Daily reward limit reached, no rewards.'] : [],
								// Like the server: the loser's card learns a little, a draw or a spectator gets nothing.
								rewards:
									winner < 0 || side < 0 || scene === 'capped'
										? undefined
										: winner === side
											? { liens: 470, cardXp: 635, playerXp: 180 }
											: { liens: 0, cardXp: 210, playerXp: 0 },
								recap: {
									clashes: winner === 1 ? [1, 3] : [3, 1],
									damage: winner === 1 ? [296, 412] : [412, 296],
									biggest:
										winner === 1
											? { side: 1, attack: 'myrtenaster_thrust', amount: 88 }
											: { side: 0, attack: 'sniper_shot', amount: 88 },
									turns: 4
								}
							}),
						200
					)
				];
				return () => timers.forEach(clearTimeout);
			},
			pick() {}
		};
	}

	function grimmEndFeed(): DuelFeed {
		return {
			subscribe(on: (m: DuelMessage) => void) {
				const f: [DuelFighter, DuelFighter] = [ruby(180, 60), beowolf(120, 55)];
				const timers = [
					setTimeout(
						() => on({ t: 'welcome', v: 1, mode: 'duel', id: 'preview-grimm', side: 0 }),
						0
					),
					setTimeout(() => on(grimmState(3, f)), 50),
					setTimeout(
						() =>
							on({
								t: 'end',
								winner: -1,
								reason: 'fled',
								notes: [],
								recap: {
									clashes: [2, 1],
									damage: [88, 45],
									biggest: { side: 0, attack: 'scythe_sweep', amount: 52 },
									turns: 3
								}
							}),
						200
					)
				];
				return () => timers.forEach(clearTimeout);
			},
			pick() {},
			flee() {}
		};
	}

	// A canned Ruby vs Beowolf fight: each pick resolves into a turn after a moment,
	// two turns, then the win with the reward line. Fleeing ends the fight at once.
	function grimmFeed(): DuelFeed {
		let emit: ((m: DuelMessage) => void) | null = null;
		let next: () => void = () => {};
		return {
			subscribe(on: (m: DuelMessage) => void) {
				emit = on;
				const timers: ReturnType<typeof setTimeout>[] = [];
				const at = (ms: number, m: DuelMessage) => timers.push(setTimeout(() => on(m), ms));
				let turned = false;
				const turn1 = () => {
					if (turned) return;
					turned = true;
					at(600, {
						t: 'turn',
						n: 1,
						events: [
							ev({ k: 'turn' }),
							ev({ k: 'clash', a: 0, atk: 'sniper_shot', txt: 'claws_strike' }),
							ev({ k: 'action', a: 0, atk: 'sniper_shot', src: 'attack' }),
							ev({ k: 'aura', a: 0, tg: 0, src: 'cost', amt: -10 }),
							ev({ k: 'damage', a: 0, tg: 1, atk: 'sniper_shot', amt: 61, hd: 44, ad: 17 }),
							ev({ k: 'status', a: 0, tg: 1, st: 'bleed', amt: 2 }),
							ev({ k: 'stunned', a: 1 }),
							ev({ k: 'aura', a: 0, tg: 0, src: 'regen', amt: 5 })
						]
					});
					at(
						600 + 4800,
						grimmState(2, [
							ruby(240, 95),
							beowolf(219, 73, [{ name: 'bleed', strength: 2, turns: 2, stat: 'health' }])
						])
					);
				};
				const turn2 = () => {
					at(600, {
						t: 'turn',
						n: 2,
						events: [
							ev({ k: 'turn' }),
							ev({ k: 'action', a: 0, atk: 'scythe_sweep' }),
							ev({ k: 'damage', a: 0, tg: 1, atk: 'scythe_sweep', amt: 96, hd: 66, ad: 30 }),
							ev({ k: 'action', a: 1, atk: 'lunge' }),
							ev({ k: 'damage', a: 1, tg: 0, atk: 'lunge', amt: 34, hd: 34, ad: 0 }),
							ev({ k: 'damage', a: 0, tg: 1, src: 'bleed', amt: 123, hd: 123, ad: 0 }),
							ev({ k: 'knockout', a: 0, tg: 1 }),
							ev({ k: 'end' })
						]
					});
					at(600 + 4200, {
						t: 'end',
						winner: 0,
						reason: 'win',
						notes: ['Paid at 50%: rewards shrink after a few fights a day.'],
						rewards: { liens: 115, cardXp: 60, playerXp: 0 },
						recap: {
							clashes: [1, 0],
							damage: [280, 34],
							biggest: { side: 0, attack: 'scythe_sweep', amount: 96 },
							turns: 2
						}
					});
				};
				let picks = 0;
				let auto: ReturnType<typeof setTimeout> | undefined;
				const step = () => {
					clearTimeout(auto);
					if (picks++ === 0) {
						turn1();
						auto = setTimeout(step, 6000 + AUTO_PICK_S * 1000);
					} else turn2();
				};
				next = step;
				at(0, { t: 'welcome', v: 1, mode: 'duel', id: 'preview-grimm', side: 0 });
				at(100, grimmState(1, [ruby(240, 100), beowolf(280, 90)]));
				// The preview plays on by itself when nobody picks, like the duel scene.
				auto = setTimeout(step, AUTO_PICK_S * 1000);
				timers.push(auto);
				return () => {
					timers.forEach(clearTimeout);
					clearTimeout(auto);
				};
			},
			pick() {
				next();
			},
			flee() {
				emit?.({
					t: 'end',
					winner: -1,
					reason: 'fled',
					notes: [],
					recap: {
						clashes: [0, 0],
						damage: [0, 0],
						biggest: { side: 0, attack: '', amount: 0 },
						turns: 1
					}
				});
			}
		};
	}

	function feed(side: number): DuelFeed {
		if (scene === 'victory' || scene === 'capped') return endFeed(side, 0);
		if (scene === 'defeat') return endFeed(side, 1);
		if (scene === 'draw') return endFeed(side, -1);
		if (scene === 'grimm') return grimmFeed();
		if (scene === 'grimm-fled') return grimmEndFeed();
		let next: () => void = () => {};
		return {
			subscribe(on: (m: DuelMessage) => void) {
				const timers: ReturnType<typeof setTimeout>[] = [];
				const at = (ms: number, m: DuelMessage) => timers.push(setTimeout(() => on(m), ms));
				let turned = false;
				const turn1 = () => {
					if (turned) return;
					turned = true;
					at(0, duelState(side, 1, [ruby(240, 100), weiss(220, 100)], [true, true]));
					at(600, {
						t: 'turn',
						n: 1,
						events: [
							ev({ k: 'turn' }),
							ev({ k: 'clash', a: 0, atk: 'sniper_shot', txt: 'myrtenaster_thrust' }),
							ev({ k: 'action', a: 0, atk: 'sniper_shot', src: 'attack' }),
							ev({ k: 'aura', a: 0, tg: 0, src: 'cost', amt: -10 }),
							ev({ k: 'damage', a: 0, tg: 1, atk: 'sniper_shot', amt: 61, hd: 44, ad: 17 }),
							ev({ k: 'status', a: 1, tg: 1, st: 'burn', amt: 2 }),
							ev({ k: 'stunned', a: 1 }),
							ev({ k: 'aura', a: 0, tg: 0, src: 'regen', amt: 5 })
						]
					});
					at(
						600 + 4800,
						duelState(side, 2, [
							ruby(240, 95),
							weiss(159, 83, [{ name: 'burn', strength: 2, turns: 2, stat: 'health' }])
						])
					);
				};
				const turn2 = () => {
					at(
						0,
						duelState(
							side,
							2,
							[
								ruby(240, 95),
								weiss(159, 83, [{ name: 'burn', strength: 2, turns: 2, stat: 'health' }])
							],
							[true, true]
						)
					);
					at(500, {
						t: 'turn',
						n: 2,
						events: [
							ev({ k: 'turn' }),
							ev({ k: 'action', a: 0, atk: 'scythe_sweep' }),
							ev({ k: 'dodge', a: 1, tg: 0, atk: 'scythe_sweep' }),
							ev({ k: 'action', a: 1, atk: 'glyph_shot' }),
							ev({ k: 'damage', a: 1, tg: 0, atk: 'glyph_shot', amt: 38, hd: 38, ad: 0 }),
							ev({ k: 'damage', a: 1, tg: 1, src: 'burn', amt: 159, hd: 159, ad: 0 }),
							ev({ k: 'knockout', a: 0, tg: 1 }),
							ev({ k: 'end' })
						]
					});
					at(500 + 3400, {
						t: 'end',
						winner: 0,
						reason: 'knockout',
						notes: [],
						rewards: side < 0 ? undefined : { liens: 470, cardXp: 635, playerXp: 180 },
						recap: {
							clashes: [1, 0],
							damage: [61 + 159, 38],
							biggest: { side: 0, attack: 'sniper_shot', amount: 159 },
							turns: 2
						}
					});
				};
				let picks = 0;
				let auto: ReturnType<typeof setTimeout> | undefined;
				const step = () => {
					clearTimeout(auto);
					if (picks++ === 0) {
						turn1();
						auto = setTimeout(step, 6000 + AUTO_PICK_S * 1000);
					} else turn2();
				};
				next = step;
				at(0, { t: 'welcome', v: 1, mode: 'duel', id: 'preview', side });
				at(100, duelState(side, 1, [ruby(240, 100), weiss(220, 100)], [false, true]));
				// A spectator watches the script run by itself; a fighter picks, or the preview plays on after a while.
				auto = setTimeout(step, AUTO_PICK_S * 1000);
				timers.push(auto);
				return () => {
					timers.forEach(clearTimeout);
					clearTimeout(auto);
				};
			},
			pick() {
				next();
			}
		};
	}
</script>

{#if dev}
	<div class="bar">
		<label>
			<input type="checkbox" bind:checked={spectator} onchange={() => run++} /> Spectator
		</label>
		<button type="button" onclick={() => run++}>Restart</button>
	</div>
	{#key run}
		<Duel
			{session}
			kind={grimmScene ? 'grimm' : 'duel'}
			source={feed(spectator && !grimmScene ? -1 : 0)}
			onLeave={() => run++}
		/>
	{/key}
{/if}

<style>
	.bar {
		position: fixed;
		z-index: 50;
		right: 8px;
		bottom: 8px;
		display: flex;
		gap: 10px;
		padding: 6px 10px;
		background: color-mix(in srgb, var(--ra-team-black) 70%, transparent);
		color: var(--ra-ink-hi);
		font: 12px var(--ra-font-mono);
		border-radius: var(--ra-radius-sm);
	}
</style>
