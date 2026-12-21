<script lang="ts">
	// The Forge: the server rolls, the screen animates. The hammer swings as
	// soon as Push is pressed and lands when the answer arrives: sparks and a
	// floating gain on a hit, a red shake and falling embers on a miss, the
	// pile sinking into the card on a bank. Reduced motion keeps short fades.
	import { onMount } from 'svelte';
	import { Button, formatEv, tierToken } from '@rwby/design-core';
	import Screen from '../activity/Screen.svelte';
	import { load, play, unlock, type SoundId } from '../sound';
	import { seen } from './coach';
	import { getCardArtUri } from '../card';
	import ForgeCoach from './ForgeCoach.svelte';
	import DustPanel from './DustPanel.svelte';
	import {
		bankForge,
		buff,
		getForgeState,
		pushForge,
		startForge,
		type ForgeSession,
		type ForgeState
	} from './api';
	import { countdown, oddsPct, soundFor, startLabel, statLine } from './forge';

	type Props = { cardId: string; onLeave: () => void; onOpenCard: (id: string) => void };
	let { cardId, onLeave, onOpenCard }: Props = $props();

	/** The swing's keyframes land the bonk here; the answer arrives no earlier. */
	const LAND_MS = 400;
	// Read once at open: the animations degrade per visit, not mid-strike.
	const reduced =
		typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

	let forge = $state<ForgeState | null>(null);
	let loadError = $state<string | null>(null);
	// The sentence under the buttons: the last answer, or why a call was refused.
	let notice = $state<{ text: string; bad: boolean } | null>(null);
	let busy = $state(false);
	let now = $state(Date.now());

	// The first-time tutorial; the ? button brings it back from step 1.
	let coaching = $state(!seen());
	let coachKey = $state(0);

	// The embers pile: one per hit of the open session, until it falls or sinks.
	type Ember = { id: number; kind: 'idle' | 'drop' | 'fall' | 'sink'; delay: number };
	let embers = $state<Ember[]>([]);
	type Float = { id: number; text: string; kind: 'gain' | 'miss' };
	let floats = $state<Float[]>([]);
	type Spark = { id: number; dx: number; dy: number; ms: number };
	let sparks = $state<Spark[]>([]);

	// Remounting the hammer replays the strike; the card's glow and shake are
	// classes held only while their sequence runs.
	let swingId = $state(0);
	let fxGlow = $state(false);
	let fxRed = $state(false);
	let fxShake = $state(false);
	let fxShimmer = $state(false);

	// Where the buff's sparkles rise from on the card, as a share of its
	// width, and how they differ, so the burst reads as scattered crystals
	// rather than a row.
	const DUST_SPARKLES = [
		{ x: 22, delay: 80, size: 14, rise: 90 },
		{ x: 48, delay: 0, size: 20, rise: 120 },
		{ x: 74, delay: 140, size: 12, rise: 80 },
		{ x: 34, delay: 260, size: 10, rise: 105 },
		{ x: 62, delay: 330, size: 16, rise: 95 }
	];

	let loadSeq = 0;
	let fxSeq = 0;
	// Spark batches clear as wholes; their own counter, apart from the element ids.
	let batchSeq = 0;

	$effect(() => {
		void reload(cardId);
	});

	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});

	onMount(() => {
		void load('combat', 'boxes');
		// Browsers only let a page make sound after a gesture.
		const wake = () => unlock();
		window.addEventListener('pointerdown', wake);
		window.addEventListener('keydown', wake);
		return () => {
			window.removeEventListener('pointerdown', wake);
			window.removeEventListener('keydown', wake);
		};
	});

	// The session the Forge is on, or the one open on another card.
	const session = $derived(
		forge?.session && forge.session.cardId === cardId ? forge.session : null
	);
	const elsewhere = $derived(
		forge?.session && forge.session.cardId !== cardId ? forge.session : null
	);

	const statText = $derived.by(() => {
		if (!forge) return '';
		const changed = forge.statsBanked ? statLine(forge.statsNow, forge.statsBanked) : [];
		if (changed.length) return `If banked: ${changed.join(' · ')}`;
		return `Stats: ${statLine(forge.statsNow).join(' · ')}`;
	});

	async function reload(id: string): Promise<void> {
		const n = ++loadSeq;
		const res = await getForgeState(id);
		if (n !== loadSeq) return;
		if (!res.ok) {
			loadError = res.error;
			return;
		}
		loadError = null;
		applyState(res.data);
	}

	function applyState(s: ForgeState, newestEmber = false): void {
		forge = s;
		setEmbers(s.session?.cardId === cardId ? s.session.pushes : 0, newestEmber);
	}

	function setEmbers(n: number, newest = false): void {
		embers = Array.from({ length: n }, (_, i) => ({
			id: i,
			kind: newest && i === n - 1 ? ('drop' as const) : ('idle' as const),
			delay: 0
		}));
	}

	function fallEmbers(): void {
		embers = embers.map((e, i) => ({ ...e, kind: 'fall' as const, delay: i * 60 }));
	}

	function sinkEmbers(): void {
		embers = embers.map((e) => ({ ...e, kind: 'sink' as const, delay: 0 }));
	}

	function burstSparks(): void {
		if (reduced) return;
		const batch: Spark[] = [];
		for (let i = 0; i < 18; i++) {
			const a = Math.random() * Math.PI - Math.PI;
			const d = 40 + Math.random() * 90;
			batch.push({
				id: fxSeq++,
				dx: Math.cos(a) * d,
				dy: Math.sin(a) * d,
				ms: 600 + Math.random() * 300
			});
		}
		sparks = [...sparks, ...batch];
		const mine = ++batchSeq;
		setTimeout(() => {
			if (batchSeq === mine) sparks = [];
		}, 950);
	}

	function floatText(text: string, kind: Float['kind']): void {
		const id = fxSeq++;
		floats = [...floats, { id, text, kind }];
		setTimeout(() => (floats = floats.filter((f) => f.id !== id)), 1200);
	}

	function flashCard(): void {
		fxGlow = true;
		setTimeout(() => (fxGlow = false), 500);
	}

	// The buff's shimmer: a Dust glow washing over the card while its new
	// pip lights. Off under reduced motion, like the sparks.
	function shimmerCard(): void {
		if (reduced) return;
		fxShimmer = true;
		setTimeout(() => (fxShimmer = false), 1500);
	}

	function clearCardFx(): void {
		fxRed = false;
		fxShake = false;
	}

	function playSounds(ids: SoundId[]): void {
		ids.forEach((id, i) => play(id, { delay: i * 0.12 }));
	}

	const wait = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

	async function doStart(): Promise<void> {
		const s = forge;
		if (busy || !s) return;
		busy = true;
		notice = null;
		clearCardFx();
		const res = await startForge(s.card.id, s.evCenti);
		if (!res.ok) {
			notice = { text: res.error, bad: true };
			await reload(s.card.id);
			busy = false;
			return;
		}
		play('coins');
		applyState(res.data);
		busy = false;
	}

	async function doPush(): Promise<void> {
		const s = session;
		if (busy || !s) return;
		busy = true;
		notice = null;
		clearCardFx();
		swingId++;
		const t0 = performance.now();
		const res = await pushForge(s.id);
		// The swing lands 400 ms in; an early answer still waits for it.
		const left = LAND_MS - (performance.now() - t0);
		if (left > 0) await wait(left);
		if (!res.ok) {
			play('clash');
			notice = { text: res.error, bad: true };
			await reload(s.cardId);
			busy = false;
			return;
		}
		const r = res.data;
		playSounds(soundFor(r));
		switch (r.step) {
			case 'hit':
				burstSparks();
				floatText(`+${formatEv(r.gained)}`, 'gain');
				flashCard();
				applyState(r.state, true);
				break;
			case 'miss':
				fxRed = true;
				if (!reduced) fxShake = true;
				fallEmbers();
				floatText('MISS', 'miss');
				await wait(720 + embers.length * 60);
				clearCardFx();
				applyState(r.state);
				notice = { text: 'Missed!', bad: true };
				break;
			case 'capped':
				sinkEmbers();
				await wait(520);
				flashCard();
				applyState(r.state);
				notice = { text: `Maxed! Banked +${formatEv(r.banked)} EV.`, bad: false };
				break;
			case 'expired':
				applyState(r.state);
				notice = { text: `Time's up. Banked +${formatEv(r.banked)} EV.`, bad: false };
				break;
		}
		busy = false;
	}

	async function doBank(): Promise<void> {
		const s = session;
		if (busy || !s || s.unbanked <= 0) return;
		busy = true;
		notice = null;
		clearCardFx();
		const res = await bankForge(s.id);
		if (!res.ok) {
			notice = { text: res.error, bad: true };
			await reload(s.cardId);
			busy = false;
			return;
		}
		playSounds(soundFor({ step: 'bank' }));
		sinkEmbers();
		await wait(520);
		flashCard();
		applyState(res.data.state);
		notice = { text: `Banked +${formatEv(res.data.banked)} EV.`, bad: false };
		busy = false;
	}

	async function doBuff(): Promise<void> {
		const s = forge;
		if (busy || !s || s.buffCost == null || s.dust < s.buffCost) return;
		busy = true;
		notice = null;
		const res = await buff(s.card.id, s.buffs);
		if (!res.ok) {
			notice = { text: res.error, bad: true };
			await reload(s.card.id);
			busy = false;
			return;
		}
		if (!reduced) play('jingle');
		applyState(res.data);
		shimmerCard();
		busy = false;
	}
</script>

<Screen title="Forge" onBack={onLeave}>
	{#snippet tools()}
		<button
			type="button"
			class="help"
			aria-label="Show the tutorial"
			title="Show the tutorial"
			onclick={() => {
				coachKey++;
				coaching = true;
			}}
		>
			?
		</button>
	{/snippet}
	{#if loadError}
		<p class="act-notice bad">{loadError}</p>
		<div class="btns">
			<Button onclick={() => onLeave()}>Back</Button>
		</div>
	{:else if !forge}
		<p class="act-empty">Loading…</p>
	{:else}
		<p class="headline">
			{forge.card.name} · Value {formatEv(forge.card.iv + forge.card.ev)}% · EV
			{formatEv(forge.card.ev)} / {forge.cap}
		</p>

		<div class="stage-wrap">
			<div class="stage" aria-hidden="true">
				<div class="pips">
					{#each embers as e (e.id)}
						<span class="pip {e.kind}" style:animation-delay={`${e.delay}ms`}></span>
					{/each}
				</div>
				{#key swingId}
					<span class="hammer" class:strike={swingId > 0}></span>
				{/key}
				<div class="anvil"></div>
				<div
					class="fcard"
					class:glow={fxGlow}
					class:redglow={fxRed}
					class:shake={fxShake}
					class:shimmer={fxShimmer}
					style="--tier: var({tierToken(forge.card.rarity, forge.card.grimm)})"
				>
					<img class="art ra-cutout" src={getCardArtUri(forge.card.cardType)} alt="" />
					<span class="fname">{forge.card.name}</span>
					<span class="fev">EV +{formatEv(forge.card.ev)}</span>
				</div>
				{#each sparks as s (s.id)}
					<span class="spark" style="--dx:{s.dx}px; --dy:{s.dy}px; --ms:{s.ms}ms"></span>
				{/each}
				{#each floats as f (f.id)}
					<span class="float {f.kind}">{f.text}</span>
				{/each}
				{#if fxShimmer}
					<!-- The buff's sparkles: a few Dust crystals rising off the card. -->
					<div class="dustfx">
						{#each DUST_SPARKLES as s, i (i)}
							<svg
								viewBox="0 0 24 24"
								style="--x:{s.x}%; --d:{s.delay}ms; --s:{s.size}px; --rise:{s.rise}px"
							>
								<path
									d="M12 1.5 C12.9 7.6 16.4 11.1 22.5 12 16.4 12.9 12.9 16.4 12 22.5 11.1 16.4 7.6 12.9 1.5 12 7.6 11.1 11.1 7.6 12 1.5 Z"
								/>
							</svg>
						{/each}
					</div>
				{/if}
			</div>
			{#key coachKey}
				{#if coaching}
					<ForgeCoach onDone={() => (coaching = false)} />
				{/if}
			{/key}
		</div>

		<p class="readout">
			{#if session}
				<span>Pile <b class="un">+{formatEv(session.unbanked)}</b></span>
				<span> · Odds <b>{oddsPct(session.nextOdds)}</b></span>
				<span> · Auto-bank in <b>{countdown(session.expiresAt, new Date(now))}</b></span>
			{:else}
				<span>Odds <b>{oddsPct(forge.firstOdds)}</b></span>
			{/if}
		</p>

		<p class="act-note">{statText}</p>

		{#if elsewhere}
			<p class="act-notice">
				You're upgrading {elsewhere.cardName}.
				<button type="button" class="act-link" onclick={() => onOpenCard(elsewhere.cardId)}>
					Go to it
				</button>
			</p>
		{/if}
		{#if !session && forge.refusal}
			<p class="act-notice bad">{forge.refusal}</p>
		{/if}

		<div class="btns">
			{#if session}
				<Button disabled={busy} onclick={() => doPush()}>Push</Button>
				<Button variant="ghost" disabled={busy || session.unbanked <= 0} onclick={() => doBank()}>
					Bank +{formatEv(session.unbanked)}
				</Button>
			{:else}
				<Button disabled={busy || !!forge.refusal || !!elsewhere} onclick={() => doStart()}>
					{startLabel(forge.fee)}
				</Button>
			{/if}
		</div>

		<DustPanel {forge} {busy} onBuff={() => doBuff()} />

		{#if notice}
			<p class="act-notice" class:bad={notice.bad}>{notice.text}</p>
		{/if}
	{/if}
</Screen>

<style>
	.headline {
		margin: 0;
		font-size: 15px;
		color: var(--ra-ink-hi);
	}

	/* The forge floor wrapper keeps the tutorial overlay bounded to the stage,
	   away from the header's Back. */
	.stage-wrap {
		position: relative;
		width: min(340px, 100%);
		margin: 0 auto;
	}

	/* The forge floor: embers pile above, the card on the anvil, the hammer
	   cocked at the upper right. */
	.stage {
		position: relative;
		width: min(340px, 100%);
		height: 250px;
		margin: 0 auto;
		border-radius: var(--ra-radius-md);
		background: radial-gradient(ellipse at 50% 70%, var(--ra-canvas-3), var(--ra-canvas-1) 70%);
		overflow: hidden;
	}

	.pips {
		position: absolute;
		left: 50%;
		top: 14px;
		transform: translateX(-50%);
		display: flex;
		gap: 6px;
		min-height: 14px;
	}
	.pip {
		width: 14px;
		height: 14px;
		border-radius: 50%;
		background: var(--ra-torch-bright);
		box-shadow: 0 0 10px var(--ra-torch);
	}
	.pip.drop {
		animation: pip-drop 0.35s cubic-bezier(0.3, 1.6, 0.6, 1);
	}
	@keyframes pip-drop {
		from {
			transform: translateY(-40px);
			opacity: 0;
		}
	}
	.pip.fall {
		animation: pip-fall 0.7s ease-in forwards;
	}
	@keyframes pip-fall {
		to {
			transform: translateY(240px) rotate(90deg);
			opacity: 0;
			background: var(--ra-team-red);
		}
	}
	.pip.sink {
		animation: pip-sink 0.5s ease-in forwards;
	}
	@keyframes pip-sink {
		to {
			transform: translateY(110px) scale(0.3);
			opacity: 0;
		}
	}

	.hammer {
		position: absolute;
		left: calc(50% + 26px);
		top: 69px;
		width: 90px;
		height: 22px;
		z-index: 1;
		transform: rotate(65deg);
		/* The origin sits on the handle's butt, giving the head a 75px arm
		   around a pivot right of the card: cocked above the card's top
		   corner when idle, sweeping down onto the card for the bonk. */
		transform-origin: 94px 50%;
	}
	.hammer::before {
		content: '';
		position: absolute;
		left: 0;
		top: -14px;
		width: 38px;
		height: 50px;
		background: var(--ra-ink-lo);
		border-radius: 4px;
	}
	.hammer::after {
		content: '';
		position: absolute;
		left: 36px;
		top: 6px;
		width: 58px;
		height: 10px;
		background: var(--ra-torch-dim);
		border-radius: 4px;
	}
	.hammer.strike {
		animation: strike 0.5s cubic-bezier(0.6, 0, 0.9, 0.4);
	}
	/* Same pivot sense as the idle pose: positive angles raise the head. The
	   strike holds the cock, pulls a little further at 55%, and lands the
	   bonk on the card's top at 80% (LAND_MS) before recoiling. */
	@keyframes strike {
		0% {
			transform: rotate(65deg);
		}
		55% {
			transform: rotate(70deg);
		}
		80% {
			transform: rotate(18deg);
		}
		100% {
			transform: rotate(65deg);
		}
	}

	.anvil {
		position: absolute;
		left: 50%;
		bottom: 36px;
		width: 170px;
		height: 40px;
		transform: translateX(-50%);
		background: linear-gradient(var(--ra-canvas-5), var(--ra-canvas-2));
		clip-path: polygon(0 0, 100% 0, 85% 45%, 70% 45%, 75% 100%, 25% 100%, 30% 45%, 15% 45%);
	}

	.fcard {
		position: absolute;
		left: 50%;
		bottom: 72px;
		transform: translateX(-50%);
		width: 110px;
		height: 150px;
		box-sizing: border-box;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: flex-end;
		gap: 2px;
		padding: 6px;
		border: 2px solid var(--tier, var(--ra-canvas-4));
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		transition: box-shadow var(--ra-duration-base);
	}
	.fcard .art {
		--ra-art-tier: var(--tier);
		position: absolute;
		top: 6px;
		left: 6px;
		/* Sized explicitly: an img with auto size ignores the inset box (preflight
		   clamps the width and derives the height from the art's aspect ratio),
		   so tall art spilled over the frame. The insets it replaces are the 6px
		   side/top padding and the 38px the name and EV need below. */
		width: calc(100% - 12px);
		height: calc(100% - 44px);
		object-fit: cover;
		/* Tall art crops vertically: keep the head, like the box-reveal cards. */
		object-position: top;
		border-radius: 4px;
	}
	.fcard .fname {
		position: relative;
		max-width: 100%;
		overflow: hidden;
		font-size: 12px;
		line-height: 14px;
		color: var(--ra-ink-hi);
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.fcard .fev {
		position: relative;
		font-family: var(--ra-font-mono);
		font-size: 11px;
		line-height: 13px;
		color: var(--ra-torch-bright);
	}
	.fcard.glow {
		box-shadow: 0 0 30px var(--ra-torch-bright);
	}
	.fcard.redglow {
		box-shadow: 0 0 30px var(--ra-team-red);
		border-color: var(--ra-team-red);
	}
	.fcard.shake {
		animation: card-shake 0.45s;
	}

	/* The buff: the card swells in a Dust glow while a band of light sweeps
	   across it, and a few crystals rise off it (.dustfx below). */
	.fcard.shimmer {
		animation: dust-pulse 1.2s ease-out;
	}

	.fcard.shimmer::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
		background: linear-gradient(
			115deg,
			transparent 35%,
			color-mix(in srgb, var(--ra-dust-bright) 75%, transparent) 50%,
			transparent 65%
		);
		background-size: 300% 100%;
		mix-blend-mode: screen;
		pointer-events: none;
		animation: dust-sweep 0.9s ease-in-out 0.1s both;
	}

	@keyframes dust-pulse {
		0% {
			transform: translateX(-50%) scale(1);
			box-shadow: none;
		}

		30% {
			transform: translateX(-50%) scale(1.06);
			border-color: var(--ra-dust-bright);
			box-shadow:
				var(--ra-dust-glow),
				0 0 40px var(--ra-dust);
		}

		100% {
			transform: translateX(-50%) scale(1);
			box-shadow: none;
		}
	}

	@keyframes dust-sweep {
		0% {
			background-position: 100% 0;
			opacity: 1;
		}

		85% {
			opacity: 1;
		}

		100% {
			background-position: 0% 0;
			opacity: 0;
		}
	}

	/* Sits over the card's box, so the sparkles start on the card. */
	.dustfx {
		position: absolute;
		left: 50%;
		bottom: 72px;
		width: 110px;
		height: 150px;
		transform: translateX(-50%);
		pointer-events: none;
	}

	.dustfx svg {
		position: absolute;
		left: var(--x);
		top: 55%;
		width: var(--s);
		height: var(--s);
		fill: var(--ra-dust-bright);
		filter: drop-shadow(0 0 4px var(--ra-dust));
		opacity: 0;
		animation: dust-rise 1.1s ease-out var(--d) both;
	}

	@keyframes dust-rise {
		0% {
			transform: translate(-50%, 0) scale(0.3) rotate(0deg);
			opacity: 0;
		}

		25% {
			opacity: 1;
		}

		100% {
			transform: translate(-50%, calc(-1 * var(--rise))) scale(1) rotate(90deg);
			opacity: 0;
		}
	}
	@keyframes card-shake {
		0%,
		100% {
			transform: translateX(-50%);
		}
		20% {
			transform: translateX(calc(-50% - 8px)) rotate(-3deg);
		}
		40% {
			transform: translateX(calc(-50% + 8px)) rotate(3deg);
		}
		60% {
			transform: translateX(calc(-50% - 5px));
		}
		80% {
			transform: translateX(calc(-50% + 5px));
		}
	}

	.spark {
		position: absolute;
		left: calc(50% + 6px);
		top: 64px;
		width: 4px;
		height: 4px;
		border-radius: 50%;
		background: var(--ra-torch-bright);
		box-shadow: 0 0 6px var(--ra-torch);
		animation: spark-fly 0.7s ease-out forwards;
		animation-duration: var(--ms, 0.7s);
	}
	@keyframes spark-fly {
		from {
			transform: translate(0, 0);
			opacity: 1;
		}
		to {
			transform: translate(var(--dx), var(--dy));
			opacity: 0;
		}
	}

	.float {
		position: absolute;
		left: 50%;
		top: 86px;
		font-family: var(--ra-font-display);
		font-weight: 700;
		font-size: 22px;
		pointer-events: none;
		animation: float-up 1.1s ease-out forwards;
	}
	.float.gain {
		color: var(--ra-torch-bright);
	}
	.float.miss {
		color: var(--ra-team-red);
	}
	@keyframes float-up {
		0% {
			opacity: 0;
			transform: translate(-50%, 0) scale(0.6);
		}
		20% {
			opacity: 1;
			transform: translate(-50%, -10px) scale(1.15);
		}
		100% {
			opacity: 0;
			transform: translate(-50%, -70px) scale(1);
		}
	}

	/* Reduced motion: nothing shakes or flies, things fade in place. */
	@media (prefers-reduced-motion: reduce) {
		.fcard.shake {
			animation: none;
		}
		.fcard.shimmer,
		.fcard.shimmer::after,
		.dustfx svg {
			animation: none;
		}
		.pip.drop,
		.hammer.strike {
			animation: none;
		}
		.pip.fall,
		.pip.sink,
		.spark {
			animation: pip-fade 0.4s ease-out forwards;
		}
		.float {
			animation: pip-fade 0.6s ease-out forwards;
		}
	}
	@keyframes pip-fade {
		to {
			opacity: 0;
		}
	}

	.readout {
		margin: 0;
		font-family: var(--ra-font-mono);
		font-size: 13px;
		color: var(--ra-ink-lo);
	}
	.readout b {
		color: var(--ra-ink-hi);
	}
	.readout .un {
		color: var(--ra-torch-bright);
	}

	/* The header's ? button, matching the arena coach's. */
	.help {
		display: inline-grid;
		place-items: center;
		width: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border-radius: var(--ra-radius-md);
		border: 1px solid var(--ra-line);
		background: var(--ra-canvas-3);
		color: var(--ra-torch);
		font: inherit;
		font-size: 1.1rem;
		font-weight: 700;
		cursor: pointer;
	}
	.help:hover {
		border-color: var(--ra-torch-dim);
	}
	.help:focus-visible {
		outline: 2px solid var(--ra-torch);
		outline-offset: 2px;
	}

	.btns {
		display: flex;
		gap: 8px;
	}
	.btns :global(.ra-btn) {
		flex: 1;
	}
</style>
