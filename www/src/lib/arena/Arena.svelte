<script lang="ts">
	import { palette, loadCanvasFonts, LienAmount } from '@rwby/design-core';
	import { onMount } from 'svelte';
	import type { ActivitySession } from '../activity/discord';
	import { load, music, play, unlock } from '../sound';
	import SkillBar from './SkillBar.svelte';
	import MuteButton from '../sound/MuteButton.svelte';
	import { ArenaNet, type EndMsg, type ServerMessage, type Snapshot } from './net';
	import { arenaCollide, type CollideWorld } from './predict';
	import { InputController } from './input';
	import { getCardIconUri } from '../card';
	import { LiveFight, hpFrac, norm } from './fight.svelte';
	import { Coach } from './coach.svelte';
	import CoachCard from './CoachCard.svelte';
	import CoachButton from './CoachButton.svelte';
	import { Renderer, type BossDisplay, type RenderState } from './draw';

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
	let overlay = $state<{ title: string; body: string; back?: boolean } | null>({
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

	let W = 960;
	let H = 640;
	let WALL = 24;
	let PILLARS: { p: { X: number; Y: number }; r: number }[] = [];

	let snap: Snapshot | null = null;
	// Sound: the boss enters once per welcome, on the first snapshot after it,
	// when the fight is visible.
	let bossEnter = false;
	const boss: BossDisplay = {
		x: 480,
		y: 320,
		tx: 480,
		ty: 320,
		fx: 0,
		fy: 1,
		r: 30,
		body: 'beast',
		moving: false,
		data: null
	};
	const fight = new LiveFight<Snapshot>(coach, { aimAtMouse, threats: () => [boss] });
	const { pred } = fight;
	let fps = 0;
	let last = performance.now();
	let lastDebug = 0;

	function world(): CollideWorld {
		return {
			w: W,
			h: H,
			wall: WALL,
			r: pred.r,
			pillars: PILLARS,
			boss: { x: boss.x, y: boss.y, r: boss.r }
		};
	}

	function aimDir(): [number, number] {
		if (!fight.input) return [0, -1];
		if (fight.input.autoAim) return norm(boss.x - pred.x, boss.y - pred.y);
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
			if (m.v !== 1) {
				location.reload();
				return;
			}
			net?.connected();
			fight.welcome(m);
			W = m.w;
			H = m.h;
			WALL = m.wall;
			PILLARS = m.pillars;
			renderer?.setWorld(W, H, WALL, PILLARS);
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
		fight.snap = m;
		if (bossEnter) {
			bossEnter = false;
			play('boss-enter');
		}
		const b = m.b;
		boss.tx = b.x;
		boss.ty = b.y;
		boss.fx = b.fx;
		boss.fy = b.fy;
		boss.r = b.r;
		boss.body = b.body;
		boss.moving = b.st === 'idle' || b.st === 'charge';
		boss.data = b;
		fight.players(m.p);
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
		if (net?.open && snap && fight.input) {
			fight.attackAnim -= dt;
			pred.step(dt, fight.myState(), fight.input.moveDir(), fight.speed, arenaCollide(world()));
			fight.sendInput();
		}
		if (renderer?.ready) {
			renderer.render(renderState(), dt);
		}
		if (Math.floor(fight.now * 2) !== Math.floor((fight.now - dt) * 2)) {
			debug = `${Math.round(fps)} fps, ${snap ? snap.p.length : 0} players`;
		}
		raf = requestAnimationFrame(frame);
	}

	function renderState(): RenderState {
		return {
			snap,
			ents: fight.ents,
			roster: fight.roster,
			meId: fight.meId,
			boss,
			pred,
			facing: fight.facing,
			attackAnim: fight.attackAnim,
			fx: fight.fx,
			texts: fight.texts,
			now: fight.now,
			joy: fight.input?.joy ?? { id: null, ox: 0, oy: 0, x: 0, y: 0 },
			meMoving: fight.moving,
			shake: fight.shake
		};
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
		renderer = new Renderer(viewEl);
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
			<div class="bar">
				<b style:transform={`scaleX(${hpFrac(hud.bossHp, hud.bossMaxHp)})`}></b>
				<i style:transform={`scaleX(${hpFrac(hud.bossHp, hud.bossMaxHp)})`}></i>
			</div>
		</div>

		<div class="sound">
			<CoachButton {coach} />
			<MuteButton />
		</div>

		{#if !hud.endTitle}
			<CoachCard {coach} />
		{/if}

		<div class="party">
			{#each fight.party as m (m.id)}
				<div class="m" class:self={m.me} class:down={m.down}>
					<img class="ra-cutout" src={getCardIconUri(m.card)} alt="" />
					<div><span class="dl">{m.dl}</span>{m.name}</div>
					<div class="bar"><i style:transform={`scaleX(${hpFrac(m.hp, m.mhp)})`}></i></div>
				</div>
			{/each}
		</div>

		{#if fight.me && fight.me.dn}
			<div class="downmsg">Knocked out, back in {Math.ceil(fight.me.dn)}…</div>
		{/if}

		{#if hud.endTitle}
			<div class="banner">
				<h2>{hud.endTitle}</h2>
				<div>{hud.endText}</div>
				{#if hud.rows.length > 0}
					<table>
						<tbody>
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
						</tbody>
					</table>
				{/if}
				{#if arenaOver}
					<button type="button" class="back" onclick={onLeave}>Back</button>
				{/if}
			</div>
		{/if}

		<div class="me">
			<div class="bars">
				<div class="lbl">
					<span>Aura</span><span>{fight.me ? `${fight.me.au} / ${fight.me.mau}` : ''}</span>
				</div>
				<div class="bar aura">
					<i style:transform={`scaleX(${fight.me ? hpFrac(fight.me.au, fight.me.mau) : 0})`}></i>
				</div>
				<div class="lbl">
					<span>Health</span><span>{fight.me ? `${fight.me.hp} / ${fight.me.mhp}` : ''}</span>
				</div>
				<div class="bar hp">
					<i style:transform={`scaleX(${fight.me ? hpFrac(fight.me.hp, fight.me.mhp) : 0})`}></i>
				</div>
			</div>
			<SkillBar
				skills={fight.skills}
				cds={fight.me?.cds ?? []}
				rcd={fight.me?.rcd ?? 0}
				rollCd={fight.rollCd}
				ch={fight.me?.ch ?? 0}
				semFull={fight.semFull}
				onSkill={(i) => fight.useSkill(i, aimDir())}
				onRoll={() => fight.roll()}
				onSemblance={() => fight.semblance()}
			/>
		</div>

		{#if debug}
			<div class="dbg">{debug}</div>
		{/if}
	</div>
{/if}

{#if overlay}
	<div class="overlay">
		<div class="box">
			<h2>{overlay.title}</h2>
			{#if overlay.body}<p>{overlay.body}</p>{/if}
			{#if overlay.back}
				<button type="button" class="back" onclick={onLeave}>Back</button>
			{/if}
		</div>
	</div>
{/if}

<style>
	canvas.view {
		position: fixed;
		inset: 0;
		width: 100%;
		height: 100%;
		image-rendering: pixelated;
		cursor: crosshair;
	}

	.overlay {
		position: fixed;
		inset: 0;
		z-index: 20;
		display: grid;
		place-items: center;
		padding: 16px;
	}

	.overlay .box {
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
		max-width: 420px;
	}

	.overlay h2 {
		margin: 0 0 6px;
		font-size: 30px;
	}

	.overlay p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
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
	.bar {
		height: 14px;
		background: var(--ra-canvas-1);
		border: 2px solid var(--ra-team-black);
		border-radius: 4px;
		overflow: hidden;
		position: relative;
	}
	.bar > i {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: var(--ra-danger);
		transition: transform 0.12s linear;
	}
	.bar > b {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: color-mix(in srgb, var(--ra-ink-hi) 53%, transparent);
		transition: transform 0.6s ease-out 0.15s;
	}
	.bossbar .bar {
		height: 18px;
	}
	.bossbar .bar > i {
		background: linear-gradient(var(--ra-danger), var(--ra-danger-dim));
	}
	.bossbar.rage .bar > i {
		background: linear-gradient(
			color-mix(in srgb, var(--ra-torch) 50%, var(--ra-danger)),
			var(--ra-danger-dim)
		);
		animation: pulse 0.5s infinite alternate;
	}
	@keyframes pulse {
		to {
			filter: brightness(1.4);
		}
	}
	.party {
		position: absolute;
		top: 10px;
		left: 10px;
		display: flex;
		flex-direction: column;
		gap: 6px;
		width: 180px;
	}
	.party .m {
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 1px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		padding: 4px 6px;
		display: grid;
		grid-template-columns: 26px 1fr;
		gap: 2px 6px;
		align-items: center;
		font-size: 12px;
	}
	.party .m img {
		width: 26px;
		height: 26px;
		border-radius: 50%;
		grid-row: span 2;
		object-fit: cover;
	}
	.party .m .bar {
		height: 6px;
		border-width: 1px;
	}
	.party .m.down {
		opacity: 0.5;
	}
	.party .m.self {
		border-color: var(--ra-torch);
	}
	.party .m .dl {
		color: var(--ra-ink-lo);
		font-size: 10px;
		float: right;
	}
	.me {
		position: absolute;
		bottom: 12px;
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		/* only the skill buttons take the pointer */
		pointer-events: none;
	}
	.me .bars {
		width: min(420px, 90vw);
		display: grid;
		gap: 3px;
	}
	.me .bars .bar.aura > i {
		background: linear-gradient(var(--ra-torch-bright), var(--ra-torch));
	}
	.me .bars .bar.hp > i {
		background: linear-gradient(var(--ra-danger-bright), var(--ra-danger-dim));
	}
	.me .bars .lbl {
		font-size: 11px;
		color: var(--ra-ink-lo);
		display: flex;
		justify-content: space-between;
	}
	.banner {
		position: absolute;
		top: 34%;
		left: 50%;
		transform: translate(-50%, -50%);
		text-align: center;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 16px 26px;
		min-width: 280px;
	}
	.banner h2 {
		margin: 0 0 6px;
		font-size: 34px;
	}
	.banner table {
		margin: 8px auto 0;
		border-collapse: collapse;
		font-size: 14px;
	}
	.banner td {
		padding: 2px 10px;
		text-align: left;
	}
	.banner td:last-child {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.star {
		text-align: center;
		color: var(--ra-team-yellow);
	}
	.back {
		margin-top: 12px;
		font: inherit;
		font-size: 15px;
		padding: 8px 22px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		color: var(--ra-ink-hi);
		cursor: pointer;
		/* the HUD swallows pointers; the Back button must take them */
		pointer-events: auto;
	}
	.back:hover {
		border-color: var(--ra-torch);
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
		.party {
			width: 118px;
			gap: 3px;
			top: calc(var(--hud-top) + 42px);
			left: max(6px, env(safe-area-inset-left));
		}
		.party .m {
			font-size: 10px;
			grid-template-columns: 18px 1fr;
			padding: 2px 4px;
		}
		.party .m img {
			width: 18px;
			height: 18px;
		}
		.bossbar {
			width: 44vw;
			top: var(--hud-top);
		}
		.bossbar .name {
			font-size: 13px;
		}
		.bossbar .bar {
			height: 10px;
		}
		/* The skills own the bottom-right corner; aura and health move up
		   to the top-left, above the party, out from under the thumbs. */
		.me {
			left: auto;
			right: max(8px, env(safe-area-inset-right));
			bottom: max(8px, env(safe-area-inset-bottom));
			transform: none;
			align-items: flex-end;
		}
		.me .bars {
			position: fixed;
			top: var(--hud-top);
			left: max(6px, env(safe-area-inset-left));
			width: min(150px, 26vw);
			gap: 1px;
		}
		.me .bars .lbl {
			font-size: 9px;
		}
		.me .bars .bar {
			height: 6px;
			border-width: 1px;
		}
		.banner {
			top: 40%;
			padding: 8px 14px;
		}
		.banner h2 {
			font-size: 24px;
		}
		.dbg {
			display: none;
		}
	}
</style>
