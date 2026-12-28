<!--
	The one footer every public page wears. It carries the secondary links
	the header leaves out (stats, changelog, developer docs, terms and
	privacy) and the support server, so the header keeps to the market and the player guide.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { navMatches } from '@rwby/design-core';
	import { SUPPORT_URL } from '#lib/site.js';

	const LINKS = [
		{ label: 'Stats', href: '/stats/' },
		{ label: 'Changelog', href: '/changelog/' },
		{ label: 'Developer guides', href: '/docs/developer/' },
		{ label: 'Terms', href: '/tos/' },
		{ label: 'Privacy', href: '/privacy/' }
	];

	const current = (href: string) => navMatches(page.url.pathname, { label: '', href });

	const linkClass =
		'text-ink-lo hover:text-torch aria-[current=page]:text-ink-hi underline-offset-2 hover:underline';
</script>

<footer class="border-line w-full border-t px-4 py-8">
	<div
		class="mx-auto flex max-w-6xl flex-col items-center gap-4 text-sm sm:flex-row sm:justify-between"
	>
		<p class="text-ink-faint">© {new Date().getFullYear()} RWBY Adventures, made by Yewolf.</p>
		<nav aria-label="Footer">
			<ul role="list" class="flex flex-wrap justify-center gap-x-5 gap-y-2">
				{#each LINKS as link (link.href)}
					<li>
						<a
							href={link.href}
							aria-current={current(link.href) ? 'page' : undefined}
							class={linkClass}
						>
							{link.label}
						</a>
					</li>
				{/each}
				<li>
					<a href={SUPPORT_URL} target="_blank" rel="noreferrer" class={linkClass}>
						Support server
					</a>
				</li>
			</ul>
		</nav>
	</div>
</footer>
