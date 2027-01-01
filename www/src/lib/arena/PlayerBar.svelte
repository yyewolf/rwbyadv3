<script lang="ts" generics="S extends FightSnapshot">
	import Bar from './Bar.svelte';
	import type { FightSnapshot, LiveFight } from './fight.svelte';
	import SkillBar from './SkillBar.svelte';

	// The player's own aura and health over their skills.

	let { fight, aimDir }: { fight: LiveFight<S>; aimDir: () => [number, number] } = $props();

	const me = $derived(fight.me);
</script>

<div class="me">
	<div class="bars">
		<div class="lbl"><span>Aura</span><span>{me ? `${me.au} / ${me.mau}` : ''}</span></div>
		<div class="aura"><Bar value={me?.au ?? 0} max={me?.mau ?? 1} /></div>
		<div class="lbl"><span>Health</span><span>{me ? `${me.hp} / ${me.mhp}` : ''}</span></div>
		<div class="health"><Bar value={me?.hp ?? 0} max={me?.mhp ?? 1} /></div>
	</div>
	<SkillBar
		skills={fight.skills}
		cds={me?.cds ?? []}
		rcd={me?.rcd ?? 0}
		rollCd={fight.rollCd}
		ch={me?.ch ?? 0}
		semFull={fight.semFull}
		onSkill={(i) => fight.useSkill(i, aimDir())}
		onRoll={() => fight.roll()}
		onSemblance={() => fight.semblance()}
	/>
</div>

<style>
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
	.bars {
		width: min(420px, 90vw);
		display: grid;
		gap: 3px;
	}
	.aura {
		--bar-fill: linear-gradient(var(--ra-torch-bright), var(--ra-torch));
	}
	.health {
		--bar-fill: linear-gradient(var(--ra-danger-bright), var(--ra-danger-dim));
	}
	.lbl {
		font-size: 11px;
		color: var(--ra-ink-lo);
		display: flex;
		justify-content: space-between;
	}
	/* Phones and short screens: thumbs on the bottom corners. The joystick
	   takes the left, so the skills sit bottom-right in a grid. */
	@media (max-height: 520px), (pointer: coarse) {
		/* The skills own the bottom-right corner; aura and health move up
		   to the top-left, above the party, out from under the thumbs. */
		.me {
			left: auto;
			right: max(8px, env(safe-area-inset-right));
			bottom: max(8px, env(safe-area-inset-bottom));
			transform: none;
			align-items: flex-end;
		}
		.bars {
			position: fixed;
			top: var(--hud-top);
			left: max(6px, env(safe-area-inset-left));
			width: min(150px, 26vw);
			gap: 1px;
			--bar-height: 6px;
			--bar-border: 1px;
		}
		.lbl {
			font-size: 9px;
		}
	}
</style>
