<script lang="ts">
	import { palette, loadCanvasFonts, LienAmount } from '@rwby/design-core';
	import { onMount } from 'svelte';
	import type { ActivitySession } from '../activity/discord';
	import { load, music, play, unlock } from '../sound';
	import EndBanner from './EndBanner.svelte';
	import FightOverlay, { type Notice } from './FightOverlay.svelte';
	import Party from './Party.svelte';
	import PlayerBar from './PlayerBar.svelte';
	import Bar from './Bar.svelte';
	import MuteButton from '../sound/MuteButton.svelte';
	import { ArenaNet, PROTOCOL, type EndMsg, type ServerMessage, type Snapshot } from './net';
	import { arenaCollide, withBodies, type Collide } from './predict';
	import { DELAY, TICK, Track } from './timeline';
	import { InputController } from './input';
	import { LiveFight, norm } from './fight.svelte';
	import { Coach } from './coach.svelte';
	import CoachCard from './CoachCard.svelte';
	import CoachButton from './CoachButton.svelte';
	import { Renderer } from './draw';
	import type { Foe } from './scene';

	let {
		session,
		mode,
		onLeave
	}: { session: ActivitySession; mode: 'arena' | 'practice'; onLeave: () => void } = $props();

	// ---------------------------------------------------------------- HUD
	type EndRow = { name: string; dl: number; liens: number | null; top: boolean };

	let hud = $state({
		joined: false,
		bossName: 'Grimm',
		bossHp: 0,
		bossMaxHp: 1,
		bossRage: false,
		timeLeft: 0,
		endTitle: '',
		endText: '',
		rows: [] as EndRow[]
	});
	let overlay = $state<Notice | null>({
		title: 'Joining the arena…',
		body: ''
	});
	// The arena's end screen: once the server's end message arrived its
	// banner and shares stay pinned, and 4010 (the arena is over) adds the
	// Back button that returns to the Activity's lobby.
	let ended = $state(false);
	let arenaOver = $state(false);
	let debug = $state('');
	const coach = new Coach('arena');

	const fmtTime = (s: number) =>
		`${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;

	// ---------------------------------------------------------------- game
	// World constants and the whole fight state are plain values: only the
	// canvas reads them, at 60 fps, so they stay out of Svelte's reactivity.
	let viewEl: HTMLCanvasElement | null = null;
	let renderer: Renderer | null = null;
	let net: ArenaNet | null = null;
	let raf = 0;

	let floor: Collide = (x, y) => ({ x, y });
	let snap: Snapshot | null = null;
	// Sound: the boss enters once per welcome, on the first snapshot after it,
	// when the fight is visible.
	let bossEnter = false;
	let boss: Foe | null = null;
	const fight = new LiveFight<Snapshot>(coach, {
		aimAtMouse,
		threats: () => (boss ? [boss] : []),
		collide: () => withBodies(floor, boss ? [{ ...boss.track.latest, r: boss.r }] : [])
	});
	const { pred } = fight;
	let fps = 0;
	let last = performance.now();

	function aimDir(): [number, number] {
		if (!fight.input) return [0, -1];
		if (fight.input.autoAim && boss) return norm(boss.x - pred.x, boss.y - pred.y);
		return aimAtMouse();
	}

	function aimAtMouse(): [number, number] {
		if (!fight.input || !renderer) return [0, -1];
		const [wx, wy] = renderer.screenToWorld(fight.input.mouse.x, fight.input.mouse.y);
		return norm(wx - pred.x, wy - pred.y);
	}

	// ---------------------------------------------------------------- messages
	function onMessage(m: ServerMessage): void {
		if (m.t === 'welcome') {
			// A protocol this client does not speak: take the freshly built page.
			if (m.v !== PROTOCOL) {
				location.reload();
				return;
			}
			net?.connected();
			fight.welcome(m);
			boss = null;
			floor = arenaCollide(m);
			renderer?.setWorld(m.w, m.h, m.wall, m.pillars);
			bossEnter = true;
			ended = false;
			overlay = null;
			hud.joined = true;
			return;
		}
		if (m.t === 'roster') {
			fight.setRoster(m.roster);
			return;
		}
		if (m.t === 'end') {
			onEnd(m);
			return;
		}
		if (m.t !== 's') return;
		snap = m;
		if (bossEnter) {
			bossEnter = false;
			play('boss-enter');
		}
		boss = Object.assign(boss ?? { track: new Track() }, m.b, {
			x: boss?.x ?? m.b.x,
			y: boss?.y ?? m.b.y
		});
		boss.track.push(m.k * TICK, m.b.x, m.b.y);
		fight.receive(m);
		fight.happenings(m);
		updateHud();
	}

	function onEnd(m: EndMsg): void {
		ended = true;
		play(m.won ? 'victory' : 'defeat');
		hud.endTitle = m.won ? 'Victory!' : 'The boss escaped.';
		hud.endText = m.won
			? `${snap?.b.name ?? 'The boss'} is down. Loot has been paid.`
			: 'Time ran out. Next fight soon…';
		hud.rows = m.shares
			.map((s) => ({ name: s.name, dl: s.damage, liens: s.liens, top: s.top }))
			.sort((a, b) => b.dl - a.dl);
	}

	function updateHud(): void {
		if (!snap) return;
		const b = snap.b;
		hud.bossName = `${b.name} (Lv 20)`;
		hud.timeLeft = snap.tl;
		hud.bossHp = b.hp;
		hud.bossMaxHp = b.mhp;
		hud.bossRage = !!b.rage;
		fight.updateHud();
		if (ended) return; // the server's end message owns the banner from here on
		if (snap.ph === 'fight') {
			hud.endTitle = '';
			hud.endText = '';
			hud.rows = [];
		} else {
			hud.endTitle = snap.ph === 'won' ? 'Victory!' : 'The boss escaped';
			hud.endText =
				snap.ph === 'won'
					? `${b.name} is down. Next fight soon…`
					: 'Time ran out. Next fight soon…';
			hud.rows = [...snap.p]
				.sort((a, c) => c.dl - a.dl)
				.map((p) => ({
					name: fight.roster.get(p.id)?.name ?? '?',
					dl: p.dl,
					liens: null,
					top: false
				}));
		}
	}

	// ---------------------------------------------------------------- loop
	function frame(t: number): void {
		const dt = Math.min(0.05, (t - last) / 1000);
		last = t;
		fight.now = t / 1000;
		fps = fps * 0.95 + (1 / Math.max(dt, 1e-3)) * 0.05;
		if (boss) Object.assign(boss, boss.track.at(fight.clock.time(fight.now) - DELAY));
		if (net?.open) fight.frame(dt);
		renderer?.render(fight, boss, dt);
		if (Math.floor(fight.now * 2) !== Math.floor((fight.now - dt) * 2)) {
			debug = `${Math.round(fps)} fps, ${snap ? snap.p.length : 0} players`;
		}
		raf = requestAnimationFrame(frame);
	}

	onMount(() => {
		void load('combat', 'ui');
		// The arena's theme eases in as a bed under the fights, once the
		// context is awake, and fades out on the way out.
		void load('music');
		music('arena-music', true);
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		void loadCanvasFonts();
		if (!viewEl) return;
		renderer = new Renderer(viewEl, window.matchMedia('(prefers-reduced-motion: reduce)').matches);
		fight.input = new InputController(viewEl, {
			connected: () => !!net?.open,
			aimDir,
			roll: () => fight.roll(),
			semblance: () => fight.semblance(),
			useSkill: (i, aim) => fight.useSkill(i, aim)
		});
		net = new ArenaNet({
			session: session.session,
			params:
				mode === 'arena'
					? { mode: 'arena', instance: session.instanceId }
					: { mode: 'practice', room: session.instanceId },
			onMessage,
			onClose: (reason) => {
				if (reason.kind === 'retry') {
					overlay = {
						title: 'Reconnecting…',
						body: 'The fight is still there; putting you back in.'
					};
				} else if (reason.kind === 'replaced') {
					overlay = {
						title: 'You opened the arena elsewhere',
						body: 'This window left the fight.'
					};
				} else if (reason.kind === 'noCard') {
					overlay = {
						title: 'No card selected',
						body: 'Select a card with /select, then reopen this Activity.'
					};
				} else if (reason.kind === 'badSession') {
					overlay = { title: 'Could not sign in', body: 'Reopen the Activity to log in again.' };
				} else if (reason.kind === 'noArena') {
					// Back to the Activity's no-arena panel (and its Practice button).
					onLeave();
				} else if (reason.kind === 'foreignInstance') {
					overlay = {
						title: 'This Activity session is not yours',
						body: 'Relaunch it from Discord.'
					};
				} else if (reason.kind === 'arenaOver') {
					// The end screen stays up; Back returns to the lobby. Before the
					// fight was even joined (the arena ended meanwhile), the same
					// Back shows on an overlay instead.
					if (hud.joined && hud.endTitle) {
						arenaOver = true;
					} else {
						overlay = { title: 'The arena is over.', body: '', back: true };
					}
				}
			}
		});
		fight.net = net;
		last = performance.now();
		fight.now = last / 1000;
		raf = requestAnimationFrame(frame);
		return () => {
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
			cancelAnimationFrame(raf);
			music('arena-music', false);
			net?.stop();
			net = null;
			fight.net = null;
			fight.input?.destroy();
			fight.input = null;
			renderer = null;
		};
	});
</script>

<canvas bind:this={viewEl} class="view" aria-label="arena"></canvas>

<svelte:window onresize={() => renderer?.resize()} />

{#if hud.joined}
	<div class="hud">
		<div class="bossbar" class:rage={hud.bossRage}>
			<div class="name"><span>{hud.bossName}</span><span>{fmtTime(hud.timeLeft)}</span></div>
			<Bar value={hud.bossHp} max={hud.bossMaxHp} trail pulse={hud.bossRage} />
		</div>

		<div class="sound">
			<CoachButton {coach} />
			<MuteButton />
		</div>

		{#if !hud.endTitle}
			<CoachCard {coach} />
		{/if}

		<Party party={fight.party} />

		{#if fight.me && fight.me.dn}
			<div class="downmsg">Knocked out, back in {Math.ceil(fight.me.dn)}…</div>
		{/if}

		{#if hud.endTitle}
			<EndBanner
				title={hud.endTitle}
				text={hud.endText}
				rows={hud.rows.length > 0 ? rows : undefined}
				leave={arenaOver ? 'Back' : undefined}
				onleave={onLeave}
			/>
		{/if}

		<PlayerBar {fight} {aimDir} />

		{#if debug}
			<div class="dbg">{debug}</div>
		{/if}
	</div>
{/if}

{#if overlay}
	<FightOverlay notice={overlay} leave="Back" onleave={onLeave} />
{/if}

{#snippet rows()}
	{#each hud.rows as row, i (i)}
		<tr>
			<td>{row.name}</td>
			<td>{row.dl}</td>
			{#if row.liens !== null}
				<td class="liens"><LienAmount amount={row.liens} /></td>
				<td class="star">{row.top ? '★' : ''}</td>
			{/if}
		</tr>
	{/each}
{/snippet}

<style>
	canvas.view {
		position: fixed;
		inset: 0;
		width: 100%;
		height: 100%;
		image-rendering: pixelated;
		cursor: crosshair;
	}

	/* HUD */
	.hud {
		position: fixed;
		inset: 0;
		pointer-events: none;
		z-index: 5;
		color: var(--ra-ink-hi);
		font-family: var(--ra-font-display);
	}
	.bossbar {
		position: absolute;
		top: 10px;
		left: 50%;
		transform: translateX(-50%);
		width: min(560px, 70vw);
		text-align: center;
	}
	.bossbar .name {
		font-size: 18px;
		font-weight: 700;
		text-shadow: 0 2px 0 var(--ra-team-black);
		display: flex;
		justify-content: space-between;
		align-items: baseline;
		gap: 8px;
	}
	.bossbar .name span:last-child {
		font-size: 14px;
		color: var(--ra-ink-lo);
	}
	.sound {
		position: absolute;
		top: 10px;
		right: 10px;
		display: flex;
		gap: 6px;
		pointer-events: auto;
	}
	.bossbar {
		--bar-height: 18px;
		--bar-fill: linear-gradient(var(--ra-danger), var(--ra-danger-dim));
	}
	.bossbar.rage {
		--bar-fill: linear-gradient(
			color-mix(in srgb, var(--ra-torch) 50%, var(--ra-danger)),
			var(--ra-danger-dim)
		);
	}
	td:last-child {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	td.star {
		text-align: center;
		color: var(--ra-team-yellow);
	}
	.downmsg {
		position: absolute;
		top: 58%;
		left: 50%;
		transform: translateX(-50%);
		font-size: 22px;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.dbg {
		position: absolute;
		bottom: 6px;
		right: 8px;
		font-size: 11px;
		color: var(--ra-ink-lo);
		pointer-events: auto;
	}
	/* Phones and short screens: thumbs on the bottom corners. The joystick
	   takes the left, so the skills sit bottom-right in a grid. */
	@media (max-height: 520px), (pointer: coarse) {
		/* Discord's own bar lies over the top of the Activity on phones */
		.hud {
			--hud-top: max(100px, calc(env(safe-area-inset-top) + 8px));
		}
		.sound {
			top: var(--hud-top);
			right: max(8px, env(safe-area-inset-right));
		}
		.bossbar {
			width: 44vw;
			--bar-height: 10px;
			top: var(--hud-top);
		}
		.bossbar .name {
			font-size: 13px;
		}
		.dbg {
			display: none;
		}
	}
</style>
