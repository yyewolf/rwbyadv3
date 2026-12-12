<script lang="ts">
	import { Button, GameCard } from '@rwby/design-core';
</script>

<svelte:head>
	<title>RWBY Design System</title>
	<meta name="description" content="Docs for the RWBY Adventures design system kit" />
</svelte:head>

<h1 class="font-display text-3xl font-bold uppercase tracking-wide text-[var(--ra-ink-hi)]">
	RWBY Design System
</h1>
<p class="mt-2 max-w-2xl text-sm text-[var(--ra-ink-lo)]">
	Svelte kit for RWBY Adventures: tokens, components, and patterns for building the game's
	interfaces.
</p>

<div class="mt-8 flex flex-wrap items-center gap-6">
	<GameCard icon="/favicon.svg" name="Rose Petal" rarity={4} level={42} iv={98} />
	<Button>Get Started</Button>
</div>
