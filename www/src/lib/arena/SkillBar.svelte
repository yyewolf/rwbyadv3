<script lang="ts">
	import { onDestroy } from 'svelte';
	import type { Skill } from './net';
	import { arc } from './touchArc';
	import { SKILL_KEYS } from './input';

	let {
		skills,
		cds,
		rcd,
		rollCd,
		ch,
		semFull,
		onSkill,
		onRoll,
		onSemblance
	}: {
		skills: Skill[];
		/** Seconds left on each skill's cooldown. */
		cds: number[];
		/** Seconds left on the roll's cooldown, and its full length. */
		rcd: number;
		rollCd: number;
		/** Semblance charge, and the charge at which it is ready. */
		ch: number;
		semFull: number;
		onSkill: (i: number) => void;
		onRoll: () => void;
		onSemblance: () => void;
	} = $props();

	const SMALL = 58;
	const kindLabel: Record<string, string> = { melee: 'melee', ranged: 'shot', dash: 'dash' };

	// Touch layout: roll nearest the thumb, then the other skills, then the
	// semblance at the top, where an accidental press is least likely.
	let ring = $derived(arc(skills.length + 1, SMALL));
	function pos(k: number): string {
		const [x, y] = ring.at[k] ?? [0, 0];
		return `--x:${x}px;--y:${y}px`;
	}

	const cdFrac = (i: number) => {
		const cd = cds[i] ?? 0;
		return cd > 0 ? cd / (skills[i]?.cd || 1) : 0;
	};
	const secs = (s: number) => (s > 0.05 ? s.toFixed(1) : '');
	let semReady = $derived(ch >= semFull);

	// Holding a skill keeps using it: each try is dropped by the game while
	// the cooldown runs, so the next one goes out as soon as it is ready.
	let timer: ReturnType<typeof setInterval> | undefined;
	let heldPointer: number | null = null;

	function hold(e: PointerEvent, i: number): void {
		e.preventDefault();
		(e.currentTarget as Element).setPointerCapture?.(e.pointerId);
		stop();
		heldPointer = e.pointerId;
		onSkill(i);
		timer = setInterval(() => onSkill(i), 50);
	}
	function release(e: PointerEvent): void {
		if (e.pointerId === heldPointer) stop();
	}
	function stop(): void {
		clearInterval(timer);
		timer = undefined;
		heldPointer = null;
	}
	onDestroy(stop);
</script>

<div class="skills" style:--r="{ring.r}px">
	{#each skills as s, i (i)}
		<button
			type="button"
			class="sk"
			class:main={i === 0}
			class:cooling={(cds[i] ?? 0) > 0.05}
			style={i === 0 ? '' : pos(i)}
			style:--cd={cdFrac(i)}
			onpointerdown={(e) => hold(e, i)}
			onpointerup={release}
			onpointercancel={release}
			onlostpointercapture={release}
			oncontextmenu={(e) => e.preventDefault()}
		>
			<span class="key">{i + 1} {(SKILL_KEYS[i] ?? '').toUpperCase()}</span>
			<span class="kind">{s.shape ?? kindLabel[s.kind] ?? s.kind}</span>
			<span class="t">{secs(cds[i] ?? 0)}</span>
			<span class="name">{s.name}</span>
		</button>
	{/each}
	<button
		type="button"
		class="sk roll"
		class:cooling={rcd > 0.05}
		style={pos(0)}
		style:--cd={rcd / (rollCd || 1)}
		onpointerdown={(e) => {
			e.preventDefault();
			onRoll();
		}}
		oncontextmenu={(e) => e.preventDefault()}
	>
		<span class="key">Space</span><span class="t">{secs(rcd)}</span><span class="name">Roll</span>
	</button>
	<button
		type="button"
		class="sk sem"
		class:ready={semReady}
		class:cooling={!semReady}
		style={pos(skills.length)}
		style:--ch={ch / (semFull || 1)}
		onpointerdown={(e) => {
			e.preventDefault();
			onSemblance();
		}}
		oncontextmenu={(e) => e.preventDefault()}
	>
		<span class="key">R</span><span class="t">{semReady ? '' : `${Math.floor(ch)}%`}</span><span
			class="name"
		>
			Semblance
		</span>
	</button>
</div>

<style>
	.skills {
		display: flex;
		gap: 6px;
		pointer-events: none;
	}
	.sk {
		width: 64px;
		height: 64px;
		border-radius: var(--ra-radius-md);
		border: 2px solid var(--ra-canvas-4);
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		color: var(--ra-ink-hi);
		font: inherit;
		font-size: 10px;
		line-height: 1.05;
		position: relative;
		overflow: hidden;
		padding: 4px;
		display: flex;
		flex-direction: column;
		justify-content: flex-end;
		align-items: center;
		text-align: center;
		cursor: pointer;
		touch-action: none;
		user-select: none;
		-webkit-user-select: none;
		-webkit-touch-callout: none;
		pointer-events: auto;
	}
	.sk .key {
		position: absolute;
		top: 3px;
		left: 5px;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
	.sk .kind {
		font-size: 9px;
		color: var(--ra-ink-lo);
		top: 4px;
		position: absolute;
		right: 4px;
	}
	.sk::after {
		content: '';
		position: absolute;
		inset: 0;
		background: conic-gradient(
			color-mix(in srgb, var(--ra-team-black) 70%, transparent) calc(var(--cd, 0) * 360deg),
			transparent 0
		);
	}
	.sk .t {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		font-size: 18px;
		font-weight: 700;
		z-index: 2;
		text-shadow: 0 2px 0 var(--ra-team-black);
	}
	.sk .name {
		position: relative;
		z-index: 1;
	}
	.sk.roll {
		border-color: var(--ra-ink);
	}
	.sk.sem {
		border-color: var(--ra-torch-dim);
	}
	.sk.sem.ready {
		border-color: var(--ra-team-yellow);
		box-shadow: 0 0 14px var(--ra-team-yellow);
		animation: pulse 0.6s infinite alternate;
	}
	.sk.sem::after {
		background: linear-gradient(
			to top,
			color-mix(in srgb, var(--ra-team-yellow) 35%, transparent) calc(var(--ch, 0) * 100%),
			color-mix(in srgb, var(--ra-team-black) 55%, transparent) 0
		);
	}
	@keyframes pulse {
		to {
			filter: brightness(1.4);
		}
	}

	/* Phones and short screens: the attack is one big button in the
	   bottom-right corner and everything else sits on an arc around it. */
	@media (max-height: 520px), (pointer: coarse) {
		.skills {
			--big: 88px;
			--small: 58px;
			display: block;
			position: relative;
			width: calc(var(--big) / 2 + var(--r) + var(--small) / 2);
			height: calc(var(--big) / 2 + var(--r) + var(--small) / 2);
		}
		.sk {
			position: absolute;
			width: var(--small);
			height: var(--small);
			right: calc(var(--big) / 2 - var(--x, 0px) - var(--small) / 2);
			bottom: calc(var(--big) / 2 + var(--y, 0px) - var(--small) / 2);
			border-radius: 50%;
			border-width: 3px;
			padding: 0 4px 9px;
			font-size: 11px;
			font-weight: 700;
			text-shadow: 0 1px 0 var(--ra-team-black);
		}
		.sk .name {
			max-width: 100%;
			overflow: hidden;
			white-space: nowrap;
			text-overflow: ellipsis;
		}
		.sk.main {
			width: var(--big);
			height: var(--big);
			right: 0;
			bottom: 0;
			border-color: var(--ra-danger);
			padding-bottom: 14px;
			font-size: 13px;
		}
		.sk .t {
			font-size: 22px;
		}
		.sk.main .t {
			font-size: 28px;
		}
		.sk .key,
		.sk .kind {
			display: none;
		}
		/* the countdown takes the middle: the name steps back */
		.sk.cooling .name {
			opacity: 0.35;
		}
		.sk:active {
			filter: brightness(1.3);
		}
	}
</style>
