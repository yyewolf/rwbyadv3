<script lang="ts">
	import { loadCanvasFonts, LienAmount, formatLienCompact } from '@rwby/design-core';
	import { onMount } from 'svelte';
	import type { ActivitySession } from '../activity/discord';
	import { ArenaNet, PROTOCOL } from '../arena/net';
	import { withBodies, type Collide } from '../arena/predict';
	import { DELAY, TICK, Track } from '../arena/timeline';
	import { InputController } from '../arena/input';
	import { getCardIconUri } from '../card';
	import { LiveFight, hpFrac, norm } from '../arena/fight.svelte';
	import { Coach } from '../arena/coach.svelte';
	import CoachCard from '../arena/CoachCard.svelte';
	import CoachButton from '../arena/CoachButton.svelte';
	import type { Foe } from '../arena/scene';
	import { DungeonRenderer } from './draw';
	import { roomCollide } from './drawRoom';
	import { layScenery } from './scenery';
	import { addTaken, boxLabel, endRows, type EndRow } from './loot';
	import { load, loop, music, play, stopGroup, unlock } from '../sound';
	import SkillBar from '../arena/SkillBar.svelte';
	import MuteButton from '../sound/MuteButton.svelte';
	import type {
		DungeonEnd,
		DungeonMessage,
		DungeonSnapshot,
		EnemySnap,
		Loot,
		MapRoom,
		PickupSnap,
		View
	} from './types';

	let {
		session,
		// dungeon-practice plays a fresh floor with nothing persisted; dungeon
		// reconnects to the player's real run through the server's state.
		mode = 'dungeon-practice',
		onLeave
	}: {
		session: ActivitySession;
		mode?: 'dungeon-practice' | 'dungeon';
		onLeave: () => void;
	} = $props();

	// ---------------------------------------------------------------- HUD
	// Read once at open: animations degrade per visit, not mid-run.
	const reduced =
		typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

	let hud = $state({
		joined: false,
		locked: false,
		loot: { liens: 0, dust: 0, boxes: {} as Record<string, number> } as Loot,
		endTitle: '',
		endText: '',
		rows: [] as EndRow[]
	});
	let overlay = $state<{ title: string; body: string; back?: boolean } | null>({
		title: 'Entering the dungeon…',
		body: ''
	});
	// The run's end screen: the server's end message pins the banner and its
	// loot, and 4011 (the run is over) adds the Close button.
	let ended = $state(false);
	let runOver = $state(false);
	const coach = new Coach('dungeon');

	let boxEntries = $derived(Object.entries(hud.loot.boxes).filter(([, n]) => n > 0));

	// ---------------------------------------------------------------- game
	// World constants and the whole run state are plain values: only the
	// canvas reads them, at 60 fps, so they stay out of Svelte's reactivity.
	let viewEl: HTMLCanvasElement | null = null;
	let renderer: DungeonRenderer | null = null;
	let net: ArenaNet<DungeonMessage> | null = null;
	let raf = 0;

	let W = 960;
	let H = 576;

	let snap: DungeonSnapshot | null = null;
	// Sound: rooms already announced, keyed by their map position, so a room
	// speaks on its first sight or first entry only.
	const announced = new Set<string>();
	let lastStep = 0;
	// The room on screen: which one, its walls, and the floor around it. They
	// come with the welcome and whenever they change.
	let roomId = -1;
	let floor: Collide = (x, y) => ({ x, y });
	let map: MapRoom[] = [];
	const enemies = new Map<number, Foe>();
	// The loot the HUD shows: counted from the pickups that left the room's
	// pickup list (the server records the take itself).
	const loot: Loot = { liens: 0, dust: 0, boxes: {} };
	let lastPk = new Map<string, PickupSnap>();

	const fight = new LiveFight<DungeonSnapshot>(coach, {
		aimAtMouse,
		threats: standing,
		collide: () =>
			withBodies(
				floor,
				standing().map((e) => ({ ...e.track.latest, r: e.r }))
			)
	});
	const { pred } = fight;

	let last = performance.now();

	// The Grimm Tab picked; none means the nearest one.
	let targetId: number | null = null;

	/** The Grimm on their feet: what can be hit, aimed at and bumped into. */
	function standing(): Foe[] {
		return [...enemies.values()].filter((e) => e.hp > 0 && e.st !== 'under');
	}

	/** The standing Grimm, nearest first. */
	function byDistance(): [number, Foe][] {
		const far = (e: Foe) => (e.x - pred.x) ** 2 + (e.y - pred.y) ** 2;
		return [...enemies.entries()]
			.filter(([, e]) => e.hp > 0 && e.st !== 'under')
			.sort(([, a], [, b]) => far(a) - far(b));
	}

	/** The Grimm the game aims at: the one Tab picked while it stands, else the nearest. */
	function target(): [number, Foe] | null {
		const picked = targetId !== null ? enemies.get(targetId) : undefined;
		if (picked && picked.hp > 0 && picked.st !== 'under') return [targetId!, picked];
		targetId = null;
		return byDistance()[0] ?? null;
	}

	function cycleTarget(): void {
		const list = byDistance();
		if (list.length === 0) return;
		const cur = target();
		const i = cur ? list.findIndex(([id]) => id === cur[0]) : -1;
		targetId = list[(i + 1) % list.length][0];
		coach.did('target');
		play('click');
	}

	function aimDir(): [number, number] {
		if (!fight.input) return [0, -1];
		if (fight.input.autoAim) {
			const t = target();
			if (t) return norm(t[1].x - pred.x, t[1].y - pred.y);
			return fight.facing;
		}
		return aimAtMouse();
	}

	function aimAtMouse(): [number, number] {
		if (!fight.input || !renderer) return [0, -1];
		const [x, y] = renderer.screenToRoom(fight.input.mouse.x, fight.input.mouse.y);
		return norm(x - pred.x, y - pred.y);
	}

	// ---------------------------------------------------------------- messages
	function onMessage(m: DungeonMessage): void {
		if (m.t === 'welcome') {
			// A protocol this client does not speak: take the freshly built page.
			if (m.v !== PROTOCOL) {
				location.reload();
				return;
			}
			net?.connected();
			fight.welcome(m);
			W = m.w;
			H = m.h;
			renderer?.setWorld(W, H);
			enemies.clear();
			lastPk = new Map();
			onView(m.view);
			ended = false;
			runOver = false;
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
		onSnapshot(m);
	}

	/** The room or the minimap changed: draw it, collide with it, announce it. */
	function onView(v: View): void {
		const here = v.map.find((r) => r.s === 'here');
		const dust = here?.r === 'dust';
		map = v.map;
		floor = roomCollide(v.room.rows, v.room.locked);
		hud.locked = v.room.locked;
		renderer?.setRoom({
			...v.room,
			dust,
			// a mine is dressed as one, every other room picks its own scenery
			scenery: layScenery(v.room.rows, here?.x ?? 0, here?.y ?? 0, dust ? 'mine' : undefined),
			off: { x: (here?.x ?? 0) * W, y: (here?.y ?? 0) * H }
		});

		if (v.room.i !== roomId) {
			// The doors swing for the whole slide.
			if (roomId >= 0) play('door');
			roomId = v.room.i;
			// The old room's Grimm and loot stay behind; the player is put
			// down inside the new one.
			enemies.clear();
			lastPk = new Map();
			fight.fx.length = fight.texts.length = 0;
			pred.jump();
			// The boss growls on every entry, the treasure and Ambrosius
			// speak on the first one only.
			if (here?.r === 'boss') play('boss-enter');
			else if (here && firstSight(here)) {
				if (here.r === 'treasure') play('latch');
				else if (here.r === 'ambrosius') play('ambrosius');
			}
		}
		// The secret room joins the minimap only once its cracked wall is
		// open: the first sight of it is the doors creaking.
		for (const r of v.map) if (r.r === 'secret' && firstSight(r)) play('creak');
	}

	function firstSight(r: MapRoom): boolean {
		const key = `${r.x},${r.y}`;
		if (announced.has(key)) return false;
		announced.add(key);
		return true;
	}

	function onSnapshot(m: DungeonSnapshot): void {
		snap = m;
		if (m.view) onView(m.view);
		const seen = new Set<number>();
		for (const e of m.en) {
			seen.add(e.id);
			meet(e, m.k * TICK);
		}
		// A Grimm that left the list died: a growl pitched down as it dissolves.
		// Another room starts with nobody, so nobody dies of it.
		for (const id of [...enemies.keys()]) {
			if (seen.has(id)) continue;
			enemies.delete(id);
			play('grimm-death');
		}
		fight.receive(m);
		fight.happenings(m);
		updateLoot(m.pk);
		updateHud();
	}

	/** Take one Grimm's news in; where it is shown stays its track's business. */
	function meet(e: EnemySnap, t: number): void {
		const old = enemies.get(e.id);
		// Flags left out of a snapshot are off, so nothing of the old one stays.
		const foe: Foe = { ...e, x: old?.x ?? e.x, y: old?.y ?? e.y, track: old?.track ?? new Track() };
		foe.track.push(t, e.x, e.y);
		enemies.set(e.id, foe);
	}

	/** The pickups that left the list were taken; a room change resets the list instead. */
	function updateLoot(pk: PickupSnap[] | undefined): void {
		// The pickups that left the list were taken; a room change resets the
		// list instead, so the old room's loot is never counted twice.
		const cur = new Map((pk ?? []).map((p) => [p.id, p]));
		for (const [id, p] of lastPk) {
			if (cur.has(id)) continue;
			addTaken(loot, p);
			// Liens chime; boxes and the crystal rattle.
			play(p.k === 'liens' ? 'coins' : 'chips');
		}
		hud.loot = { liens: loot.liens, dust: loot.dust, boxes: { ...loot.boxes } };
		lastPk = cur;
	}

	function onEnd(m: DungeonEnd): void {
		ended = true;
		play(m.won ? 'victory' : 'defeat');
		hud.endTitle = m.won ? 'The run is won!' : 'Knocked out.';
		hud.endText = m.won
			? 'The boss room is cleared. Loot has been kept.'
			: 'The run ends here. Half of the loot was kept.';
		hud.rows = endRows(m);
	}

	function updateHud(): void {
		if (!snap) return;
		fight.updateHud();
		if (ended) return; // the server's end message owns the banner from here on
		if (snap.ph === 'fight') {
			hud.endTitle = '';
			hud.endText = '';
			hud.rows = [];
		} else {
			hud.endTitle = snap.ph === 'won' ? 'The run is won!' : 'Knocked out.';
			hud.endText = snap.ph === 'won' ? 'The boss is down.' : 'The run ends here.';
			hud.rows = [];
		}
	}

	/** Leave for good: inside Discord the Activity closes, in a dev browser back to the lobby. */
	function close(): void {
		if (session.sdk) session.sdk.close(1000, 'the run is over');
		else onLeave();
	}

	// ---------------------------------------------------------------- loop
	function frame(t: number): void {
		const dt = Math.min(0.05, (t - last) / 1000);
		last = t;
		fight.now = t / 1000;
		const past = fight.clock.time(fight.now) - DELAY;
		for (const e of enemies.values()) Object.assign(e, e.track.at(past));
		if (net?.open) {
			const px = pred.x;
			const py = pred.y;
			fight.frame(dt);
			// Footsteps while the player actually walks, one at most every
			// 320 ms: pushing a wall or lying down stays silent.
			if (
				fight.moving &&
				!fight.me?.dn &&
				Math.abs(pred.x - px) + Math.abs(pred.y - py) > 0.05 &&
				fight.now - lastStep >= 0.32
			) {
				lastStep = fight.now;
				play('step');
			}
		}
		const aimed = fight.input?.autoAim && snap?.ph === 'fight' ? target() : null;
		renderer?.render(
			fight,
			{
				map,
				foes: enemies.values(),
				pickups: lastPk.values(),
				target: aimed?.[1] ?? null,
				picked: targetId !== null
			},
			dt
		);
		raf = requestAnimationFrame(frame);
	}

	onMount(() => {
		void load('combat', 'ui');
		void load('dungeon');
		// The torches burn for the whole visit: the loop waits for a gesture
		// and for its file to decode, then fades in.
		loop('fire-loop');
		// The dungeon's theme eases in as a bed under the ambience, once the
		// context is awake, and fades out on the way out.
		void load('music');
		music('dungeon-music', true);
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		void loadCanvasFonts();
		if (!viewEl) return;
		renderer = new DungeonRenderer(viewEl, reduced);
		fight.input = new InputController(viewEl, {
			connected: () => !!net?.open,
			aimDir,
			roll: () => fight.roll(),
			semblance: () => fight.semblance(),
			useSkill: (i, aim) => fight.useSkill(i, aim),
			cycleTarget
		});
		net = new ArenaNet<DungeonMessage>({
			session: session.session,
			params: { mode },
			onMessage,
			onClose: (reason) => {
				if (reason.kind === 'retry') {
					overlay = {
						title: 'Reconnecting…',
						body: 'The run is still there; putting you back in.'
					};
				} else if (reason.kind === 'replaced') {
					overlay = {
						title: 'You opened the dungeon elsewhere',
						body: 'This window left the run.'
					};
				} else if (reason.kind === 'noCard') {
					overlay = {
						title: 'No card selected',
						body: 'Select a card with /select, then reopen this Activity.'
					};
				} else if (reason.kind === 'badSession') {
					overlay = { title: 'Could not sign in', body: 'Reopen the Activity to log in again.' };
				} else if (reason.kind === 'noRun') {
					overlay = {
						title: 'You have no dungeon run.',
						body: 'Use /dungeons in Discord to start one.',
						back: true
					};
				} else if (reason.kind === 'runOver') {
					// The end screen stays up; Close ends the Activity. Before the
					// run was even joined, the same Close shows on an overlay.
					if (hud.joined && hud.endTitle) {
						runOver = true;
					} else {
						overlay = { title: 'The run is over.', body: '', back: true };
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
			// Leaving mid-sound stops everything this view started, the
			// fire loop with a longer fade, the theme longer still.
			music('dungeon-music', false);
			stopGroup('dungeon', 400);
			stopGroup('combat');
			net?.stop();
			net = null;
			fight.net = null;
			fight.input?.destroy();
			fight.input = null;
			renderer = null;
		};
	});
</script>

<canvas bind:this={viewEl} class="view" aria-label="dungeon"></canvas>

<svelte:window onresize={() => renderer?.resize()} />

{#if hud.joined}
	<div class="hud">
		<div class="loot">
			<span class="liens">{formatLienCompact(hud.loot.liens)}</span>
			{#if hud.loot.dust > 0}
				<span class="dust">✨ {hud.loot.dust}</span>
			{/if}
			{#each boxEntries as [kind, n] (kind)}
				<span class="box">×{n} {boxLabel(kind)}</span>
			{/each}
			<span class="sound"><CoachButton {coach} /><MuteButton /></span>
		</div>

		{#if hud.locked && !hud.endTitle}
			<div class="lockedmsg">Doors sealed. Clear the room.</div>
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

		{#if !hud.endTitle}
			<CoachCard {coach} />
		{/if}

		{#if fight.me && fight.me.dn}
			<div class="downmsg">Knocked out…</div>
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
									<td class:dust={row.dust}>{row.label}</td>
									<td class="liens" class:dust={row.dust && row.n !== null}>
										{#if row.n !== null}
											{#if row.liens}
												<LienAmount amount={row.n} />
											{:else if row.dust}
												✨ {row.n}
											{:else}
												{row.n}
											{/if}
										{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				{/if}
				{#if runOver}
					<button type="button" class="back" onclick={close}>Close</button>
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
	</div>
{/if}

{#if overlay}
	<div class="overlay">
		<div class="box">
			<h2>{overlay.title}</h2>
			{#if overlay.body}<p>{overlay.body}</p>{/if}
			{#if overlay.back}
				<button type="button" class="back" onclick={close}>Close</button>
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
	.loot {
		position: absolute;
		top: 10px;
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		gap: 12px;
		font-size: 18px;
		font-weight: 700;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.loot .liens {
		color: var(--ra-team-yellow);
	}
	.loot .dust {
		color: var(--ra-dust);
	}
	.loot .box {
		color: var(--ra-ink);
		font-size: 14px;
		align-self: center;
	}
	.loot .sound {
		align-self: center;
		display: flex;
		gap: 6px;
		pointer-events: auto;
	}
	.lockedmsg {
		position: absolute;
		top: 42px;
		left: 50%;
		transform: translateX(-50%);
		font-size: 14px;
		color: var(--ra-danger-bright);
		text-shadow: 0 2px 0 var(--ra-team-black);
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
	.me .bars .bar {
		height: 14px;
		background: var(--ra-canvas-1);
		border: 2px solid var(--ra-team-black);
		border-radius: 4px;
		overflow: hidden;
		position: relative;
	}
	.me .bars .bar > i {
		position: absolute;
		inset: 0;
		transform-origin: left;
		background: var(--ra-danger);
		transition: transform 0.12s linear;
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
	.banner td.liens {
		text-align: right;
		color: var(--ra-team-yellow);
	}
	.banner td.dust {
		color: var(--ra-dust-bright);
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
	/* Phones and short screens: thumbs on the bottom corners. The joystick
	   takes the left, so the skills sit bottom-right in a grid. */
	@media (max-height: 520px), (pointer: coarse) {
		/* Discord's own bar lies over the top of the Activity on phones;
		   TOP_PX keeps the room clear of it too */
		.hud {
			--hud-top: max(100px, calc(env(safe-area-inset-top) + 8px));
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
		.loot {
			font-size: 14px;
			top: var(--hud-top);
		}
		.loot .box {
			font-size: 11px;
		}
		.lockedmsg {
			top: calc(var(--hud-top) + 26px);
			font-size: 11px;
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
	}
</style>
