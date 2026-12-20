<!--
	Dev sheet for the brand mark. Each variant is shown at
	the sizes Discord and the browser actually use: a profile popout, a chat
	message, the member list, and the favicon. The Discord chrome colors below
	imitate Discord's own themes, not our palette, so they live here as local
	properties instead of design tokens.
-->
<script lang="ts">
	import Mark, { type MarkId } from '#lib/brand/Mark.svelte';

	const groups: { name: string; marks: { id: MarkId; label: string; note: string }[] }[] = [
		{
			name: 'Mark',
			marks: [
				{ id: 'card', label: 'Card and rose', note: 'Bot avatar and app icon.' },
				{ id: 'rose', label: 'Rose', note: 'Favicon, where the card frame is too small to read.' }
			]
		}
	];
</script>

<svelte:head><title>Brand mark</title></svelte:head>

<main class="sheet">
	<h1 class="font-display">Brand mark</h1>
	<p class="lead">
		Circles are Discord crops. Sizes: 128 (upload preview), 80 (profile), 40 (chat), 32 (member
		list), 16 (favicon).
	</p>

	{#each groups as g (g.name)}
		<h2 class="font-display">{g.name}</h2>
		<div class="grid">
			{#each g.marks as m (m.id)}
				<section class="cand">
					<header>
						<h3 class="font-display">{m.label}</h3>
						<p>{m.note}</p>
					</header>

					<div class="sizes">
						<div class="square"><Mark id={m.id} size={128} title={m.label} /></div>
						<div class="circle"><Mark id={m.id} size={128} /></div>
						<div class="circle"><Mark id={m.id} size={80} /></div>
						<div class="circle"><Mark id={m.id} size={40} /></div>
						<div class="circle"><Mark id={m.id} size={32} /></div>
						<div class="fav"><Mark id={m.id} size={16} /></div>
					</div>

					{#each ['dark', 'light'] as theme (theme)}
						<div class="discord {theme}">
							<div class="msg">
								<div class="circle"><Mark id={m.id} size={40} /></div>
								<div>
									<div class="who">
										<span class="name">RWBY Adventures</span>
										<span class="app">APP</span>
										<span class="time">Today at 21:04</span>
									</div>
									<div class="text">A wild card appeared! Use /claim before someone else does.</div>
								</div>
							</div>
							<div class="member">
								<div class="circle"><Mark id={m.id} size={32} /></div>
								<span class="name">RWBY Adventures</span>
							</div>
						</div>
					{/each}
				</section>
			{/each}
		</div>
	{/each}
</main>

<style>
	.sheet {
		min-height: 100vh;
		padding: 2rem clamp(1rem, 4vw, 3rem) 4rem;
		background: var(--ra-canvas-0);
		color: var(--ra-ink);
	}
	h1 {
		color: var(--ra-ink-hi);
		font-size: 1.75rem;
	}
	h2 {
		margin: 2.5rem 0 1rem;
		color: var(--ra-torch-bright);
		font-size: 1.25rem;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.lead {
		color: var(--ra-ink-lo);
	}
	.grid {
		display: grid;
		gap: 1.25rem;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 30rem), 1fr));
	}
	.cand {
		padding: 1.25rem;
		border: 1px solid var(--ra-canvas-4);
		border-radius: 0.75rem;
		background: var(--ra-canvas-1);
	}
	h3 {
		color: var(--ra-ink-hi);
		font-size: 1.1rem;
	}
	header p {
		margin-top: 0.25rem;
		color: var(--ra-ink-lo);
		font-size: 0.875rem;
	}
	.sizes {
		display: flex;
		flex-wrap: wrap;
		gap: 1rem;
		align-items: center;
		margin: 1rem 0;
	}
	.circle,
	.square,
	.fav {
		display: grid;
		flex: none;
		overflow: hidden;
	}
	.circle {
		border-radius: 50%;
	}
	.square {
		border-radius: 0.5rem;
	}
	.fav {
		border-radius: 3px;
	}

	/* Discord chrome, imitated. */
	.discord {
		--dc-bg: #313338;
		--dc-name: #f2f3f5;
		--dc-text: #dbdee1;
		--dc-muted: #949ba4;
		--dc-app: #5865f2;
		--dc-side: #2b2d31;
		display: flex;
		flex-wrap: wrap;
		gap: 1rem;
		align-items: center;
		justify-content: space-between;
		margin-top: 0.5rem;
		padding: 0.75rem 1rem;
		border-radius: 0.5rem;
		background: var(--dc-bg);
		font-family: system-ui, sans-serif;
	}
	.discord.light {
		--dc-bg: #ffffff;
		--dc-name: #060607;
		--dc-text: #313338;
		--dc-muted: #5c5e66;
		--dc-side: #f2f3f5;
	}
	.msg {
		display: flex;
		gap: 0.75rem;
		align-items: flex-start;
		min-width: 0;
		flex: 1 1 18rem;
	}
	.who {
		display: flex;
		gap: 0.4rem;
		align-items: center;
	}
	.name {
		color: var(--dc-name);
		font-weight: 600;
		font-size: 0.95rem;
	}
	.app {
		padding: 0 0.3rem;
		border-radius: 0.2rem;
		background: var(--dc-app);
		color: #ffffff;
		font-size: 0.625rem;
		font-weight: 700;
	}
	.time {
		color: var(--dc-muted);
		font-size: 0.75rem;
	}
	.text {
		color: var(--dc-text);
		font-size: 0.9rem;
	}
	.member {
		display: flex;
		gap: 0.6rem;
		align-items: center;
		padding: 0.35rem 0.6rem;
		border-radius: 0.35rem;
		background: var(--dc-side);
	}
	.member .name {
		font-size: 0.875rem;
		font-weight: 500;
	}
</style>
