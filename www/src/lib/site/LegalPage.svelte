<!--
	The frame of the terms and the privacy policy: head tags, site header,
	the date of the last change and the text itself in docs prose. Both pages
	are linked from the Discord application, so their paths must not move.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { SITE_URL } from '#lib/site.js';
	import SiteHeader from './SiteHeader.svelte';
	import SiteFooter from './SiteFooter.svelte';

	let {
		title,
		description,
		path,
		updated,
		children
	}: {
		title: string;
		description: string;
		path: '/tos/' | '/privacy/';
		/** The day the text last changed, as YYYY-MM-DD. */
		updated: string;
		children: Snippet;
	} = $props();

	// UTC on both sides, so the prerendered date matches every visitor's.
	const updatedText = $derived(
		new Date(updated).toLocaleDateString('en-GB', {
			day: 'numeric',
			month: 'long',
			year: 'numeric',
			timeZone: 'UTC'
		})
	);
</script>

<svelte:head>
	<title>{title} · RWBY Adventures</title>
	<meta name="description" content={description} />
	<link rel="canonical" href="{SITE_URL}{path}" />
	<meta property="og:title" content="{title} · RWBY Adventures" />
	<meta property="og:description" content={description} />
	<meta property="og:url" content="{SITE_URL}{path}" />
</svelte:head>

<div class="ra-backdrop font-body min-h-screen">
	<SiteHeader />
	<main id="main" class="mx-auto max-w-2xl px-4 py-12 sm:px-6 sm:py-16">
		<h1 class="font-display text-ink-hi text-4xl font-bold tracking-tight">{title}</h1>
		<p class="text-ink-lo mt-3 text-sm">
			Last updated <time datetime={updated}>{updatedText}</time>
		</p>
		<!-- The typography plugin quotes inline code with backticks; the chip is enough. -->
		<article
			class="ra-prose prose prose-code:before:content-none prose-code:after:content-none mt-8 max-w-none"
		>
			{@render children()}
		</article>
	</main>
	<SiteFooter />
</div>
