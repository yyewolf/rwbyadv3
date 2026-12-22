<script lang="ts">
	import { Button, GameCard } from '@rwby/design-core';
	import { getCardArtUri } from '../card';
	import Screen from './Screen.svelte';

	// The Activity's welcome: what a Discord user without an account sees on
	// their first open. Begin creates the same account /begin does, then the
	// page takes them to their starter box. A veteran's start claims their
	// welcome-back pack: its text shows here before moving on.

	type Props = {
		/** Creates the account and logs in; resolves to the veteran
		 * welcome-back text, "" for a plain start. */
		onBegin: () => Promise<string>;
		/** Leaves the welcome: for the boxes screen, or Home when the player
		 * skipped ahead. */
		onDone: (to: 'boxes' | 'home') => void;
	};
	let { onBegin, onDone }: Props = $props();

	let busy = $state(false);
	let failed = $state(false);
	let welcomeBack = $state('');

	// Team RWBY, fanned out behind the title.
	const FAN = [
		{ id: 'ruby', name: 'Ruby Rose' },
		{ id: 'weiss-schnee', name: 'Weiss Schnee' },
		{ id: 'blake-belladonna', name: 'Blake Belladonna' },
		{ id: 'yang-xiao-long', name: 'Yang Xiao Long' }
	];

	// Where Begin goes once the account exists. A veteran stops on the
	// welcome-back text first, whichever button they pressed.
	let dest = $state<'boxes' | 'home'>('boxes');

	async function begin(to: 'boxes' | 'home'): Promise<void> {
		dest = to;
		busy = true;
		failed = false;
		try {
			welcomeBack = await onBegin();
			if (!welcomeBack) onDone(to);
		} catch (e) {
			console.error('the Activity could not begin', e);
			failed = true;
		} finally {
			busy = false;
		}
	}

	// The welcome-back text is the bot's Discord markdown: bold markers only,
	// shown as plain lines here.
	const backLines = $derived(
		welcomeBack
			.replaceAll('**', '')
			.split('\n')
			.filter((l) => l.trim() !== '')
	);
</script>

<Screen title="Welcome to RWBY Adventures">
	{#snippet subtitle()}A card game set in Remnant, played right here in Discord.{/snippet}

	<div class="fan" aria-hidden="true">
		{#each FAN as c, i (c.id)}
			<div class="slot" style="--i: {i - (FAN.length - 1) / 2}">
				<GameCard icon={getCardArtUri(c.id)} cutout name={c.name} rarity={i + 1} size="sm" />
			</div>
		{/each}
	</div>

	{#if welcomeBack}
		<section class="act-section" aria-label="Welcome back">
			<h3 class="act-label">Welcome back</h3>
			<div class="act-notice">
				{#each backLines as line (line)}<p>{line}</p>{/each}
			</div>
			<Button onclick={() => onDone(dest)}>
				{dest === 'home' ? 'Go to Home' : 'Open your boxes'}
			</Button>
		</section>
	{:else}
		<section class="act-section" aria-label="How it starts">
			<ol class="act-list">
				<li class="act-row">
					<span class="num">1</span>
					<span class="act-text">
						<span class="act-title">Open your starter box</span>
						<span class="act-sub">Your first card becomes your fighter.</span>
					</span>
				</li>
				<li class="act-row">
					<span class="num">2</span>
					<span class="act-text">
						<span class="act-title">Try a practice run</span>
						<span class="act-sub">Arena and dungeon practice are free.</span>
					</span>
				</li>
				<li class="act-row">
					<span class="num">3</span>
					<span class="act-text">
						<span class="act-title">Fight for real</span>
						<span class="act-sub">Dungeons and Grimm pay liens, XP and boxes.</span>
					</span>
				</li>
			</ol>
			<Button onclick={() => begin('boxes')} disabled={busy}>
				{busy ? 'Starting…' : 'Begin your adventure'}
			</Button>
			<button type="button" class="act-link skip" disabled={busy} onclick={() => begin('home')}>
				I know the game: start and skip to Home
			</button>
			{#if failed}<p class="act-note warn">That did not work. Try again.</p>{/if}
		</section>
	{/if}

	<p class="legal">
		A fan game, not endorsed by Rooster Teeth. RWBY is a trademark of Rooster Teeth Productions,
		LLC.
	</p>
</Screen>

<style>
	.fan {
		display: flex;
		justify-content: center;
		padding: 8px 0 4px;
	}
	/* The cards overlap and tilt out from the middle one. */
	.slot {
		margin: 0 -12px;
		transform: rotate(calc(var(--i) * 6deg)) translateY(calc(var(--i) * var(--i) * 6px));
	}
	@media (max-width: 480px) {
		.slot {
			margin: 0 -44px;
		}
	}
	@media (prefers-reduced-motion: no-preference) {
		.slot {
			animation: deal 480ms var(--ra-ease-out) backwards;
			animation-delay: calc((var(--i) + 2) * 70ms);
		}
	}
	@keyframes deal {
		from {
			opacity: 0;
			transform: translateY(24px);
		}
	}

	.num {
		width: 32px;
		height: 32px;
		flex-shrink: 0;
		display: grid;
		place-items: center;
		border-radius: 999px;
		border: 2px solid var(--ra-torch);
		font-family: var(--ra-font-display);
		color: var(--ra-ink-hi);
	}

	.act-notice p {
		margin: 0;
		line-height: 1.5;
	}

	.skip {
		align-self: center;
		font-size: 14px;
	}
	.skip:disabled {
		opacity: 0.45;
		cursor: not-allowed;
	}

	.legal {
		margin: 0;
		font-size: 12px;
		color: var(--ra-ink-lo);
	}
</style>
