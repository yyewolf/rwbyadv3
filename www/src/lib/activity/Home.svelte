<script lang="ts" module>
	export type HomeCard = { id: string; cardType: string; name: string; level: number };
	export type HomeArena = { id: string; boss: string; bossName: string; endsAt: number };
	export type HomeDuel = { id: string; names: [string, string]; turn: number };
	export type HomeTarget =
		| { kind: 'arena' | 'practice' | 'dungeon' | 'dungeon-practice' }
		| { kind: 'duel'; id?: string }
		| { kind: 'trades' | 'boxes' | 'settings' };
</script>

<script lang="ts">
	// The Activity's Home: every Back lands here. It shows what is live for the
	// player (their duel, their dungeon run, the guild's arena, the duels in
	// this channel) and opens every other screen.

	type Props = {
		name: string;
		card: HomeCard | null;
		/** False until the arena state answered; the live section waits on it. */
		loaded: boolean;
		arena: HomeArena | null;
		nextAt: number | null;
		/** The player's active dungeon run. */
		dungeon: { id: string } | null;
		/** The player's own open duel. */
		duel: { id: string } | null;
		channelDuels: HomeDuel[];
		/** Unopened boxes, or null while unknown. */
		boxes: number | null;
		onGo: (target: HomeTarget) => void;
	};
	let { name, card, loaded, arena, nextAt, dungeon, duel, channelDuels, boxes, onGo }: Props =
		$props();

	// The relative times tick while Home stays open.
	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 15_000);
		return () => clearInterval(t);
	});

	function relTime(unix: number): string {
		const s = Math.max(0, Math.round(unix - now / 1000));
		if (s < 60) return `${s} s`;
		const m = Math.ceil(s / 60);
		if (m < 60) return `${m} min`;
		const h = Math.floor(m / 60);
		const rem = m % 60;
		return rem ? `${h} h ${rem} min` : `${h} h`;
	}

	const live = $derived(!!duel || !!dungeon || !!arena || channelDuels.length > 0);
	// Channel duels the player is not fighting in themselves.
	const watchable = $derived(channelDuels.filter((d) => d.id !== duel?.id));
</script>

<div class="home">
	<header>
		<h1>Hello {name}</h1>
		{#if card}
			<p class="card">
				Fighting with <strong>{card.name}</strong> <span class="lvl">Lv {card.level}</span>
			</p>
		{:else}
			<p class="card warn">No card selected. Pick one with /select to fight.</p>
		{/if}
	</header>

	{#if loaded && live}
		<section aria-label="Happening now">
			<h2>Happening now</h2>
			<ul class="live">
				{#if arena}
					<li class="hot">
						<span>
							{arena.bossName} is attacking <small>ends in {relTime(arena.endsAt)}</small>
						</span>
						<button
							type="button"
							class="cta"
							disabled={!card}
							onclick={() => onGo({ kind: 'arena' })}
						>
							Join
						</button>
					</li>
				{/if}
				{#if dungeon}
					<li class="gold">
						<span>Your dungeon run</span>
						<button type="button" class="cta" onclick={() => onGo({ kind: 'dungeon' })}>
							Continue
						</button>
					</li>
				{/if}
				{#if duel}
					<li class="hot">
						<span>Your duel is waiting</span>
						<button type="button" class="cta" onclick={() => onGo({ kind: 'duel' })}>Resume</button>
					</li>
				{/if}
				{#each watchable as d (d.id)}
					<li>
						<span>{d.names[0]} vs {d.names[1]} <small>turn {d.turn}</small></span>
						<button type="button" class="cta" onclick={() => onGo({ kind: 'duel', id: d.id })}>
							Watch
						</button>
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	<section aria-label="Play">
		<h2>Play</h2>
		<div class="grid">
			<button
				type="button"
				class="tile"
				disabled={!card}
				onclick={() => onGo({ kind: 'practice' })}
			>
				<span class="title">Arena practice</span>
			</button>
			<button
				type="button"
				class="tile gold"
				disabled={!card}
				onclick={() => onGo({ kind: 'dungeon-practice' })}
			>
				<span class="title">Dungeon practice</span>
			</button>
		</div>
		{#if loaded && !arena && nextAt !== null}
			<p class="note">The next arena can appear in {relTime(nextAt)}.</p>
		{/if}
	</section>

	<section aria-label="Your things">
		<h2>Your things</h2>
		<div class="grid">
			<button type="button" class="tile" onclick={() => onGo({ kind: 'boxes' })}>
				<span class="title">
					Boxes
					{#if boxes}<span class="badge">{boxes}</span>{/if}
				</span>
				<small>{boxes ? 'Ready to open' : 'Open loot boxes'}</small>
			</button>
			<button type="button" class="tile" onclick={() => onGo({ kind: 'trades' })}>
				<span class="title">Trades</span>
				<small>Offers and inbox</small>
			</button>
			<button type="button" class="tile" onclick={() => onGo({ kind: 'settings' })}>
				<span class="title">Settings</span>
				<small>Sound and server</small>
			</button>
		</div>
	</section>
</div>

<style>
	.home {
		width: min(480px, 100%);
		max-height: 100%;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
		gap: 18px;
		background: color-mix(in srgb, var(--ra-canvas-1) 88%, transparent);
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-md);
		padding: 22px;
	}

	header {
		text-align: center;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}

	h1 {
		margin: 0;
		font-family: var(--ra-font-display);
		font-size: 26px;
		letter-spacing: 1px;
	}

	h2 {
		margin: 0 0 8px;
		font-family: var(--ra-font-display);
		font-size: 15px;
		letter-spacing: 1px;
		text-transform: uppercase;
		color: var(--ra-ink-lo);
	}

	p {
		margin: 0;
		color: var(--ra-ink-lo);
		line-height: 1.5;
	}

	.card strong {
		color: var(--ra-ink-hi);
	}

	.lvl {
		color: var(--ra-team-yellow);
		font-size: 14px;
	}

	.warn {
		color: var(--ra-team-yellow);
	}

	.note {
		margin-top: 8px;
		font-size: 14px;
	}

	.live {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.live li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 8px 10px 8px 12px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-2);
	}

	.live li.hot {
		border-color: var(--ra-torch);
	}

	.live li.gold {
		border-color: var(--ra-team-yellow);
	}

	.live small {
		display: block;
		color: var(--ra-ink-lo);
		font-size: 13px;
	}

	.cta {
		flex-shrink: 0;
		font: inherit;
		font-size: 16px;
		padding: 6px 18px;
		border: 2px solid var(--ra-torch);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-1);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}

	.cta:hover:not(:disabled) {
		background: var(--ra-canvas-3);
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(130px, 1fr));
		gap: 8px;
	}

	.tile {
		font: inherit;
		text-align: left;
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 12px;
		border: 2px solid var(--ra-canvas-4);
		border-radius: var(--ra-radius-sm);
		background: var(--ra-canvas-2);
		color: var(--ra-ink-hi);
		cursor: pointer;
	}

	.tile:hover:not(:disabled) {
		border-color: var(--ra-torch);
		background: var(--ra-canvas-3);
	}

	.tile.gold .title {
		color: var(--ra-team-yellow);
	}

	.tile .title {
		font-size: 17px;
		display: flex;
		align-items: center;
		gap: 6px;
	}

	.tile small {
		color: var(--ra-ink-lo);
		font-size: 13px;
	}

	.badge {
		font-size: 12px;
		line-height: 1;
		padding: 3px 7px;
		border-radius: 999px;
		background: var(--ra-torch);
		color: var(--ra-canvas-0);
	}

	button:disabled {
		opacity: 0.45;
		cursor: not-allowed;
	}
</style>
