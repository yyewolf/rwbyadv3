<script lang="ts">
	import { page } from '$app/state';
	import {
		DEV_DOC_GROUPS,
		DEV_DOC_PAGES,
		DOC_GROUPS,
		DOC_PAGES,
		devDocHref,
		docHref
	} from '#lib/docs/manifest.js';

	let { children } = $props();

	// The docs hold two books, the player guide and the developer docs. The
	// URL decides which one the sidebar lists.
	const developer = $derived(page.url.pathname.startsWith('/docs/developer/'));

	type NavGroup = { group: string; links: { title: string; href: string }[] };

	const groups: NavGroup[] = $derived(
		developer
			? DEV_DOC_GROUPS.map((group) => ({
					group,
					links: DEV_DOC_PAGES.filter((p) => p.group === group).map((p) => ({
						title: p.title,
						href: devDocHref(p.slug)
					}))
				}))
			: DOC_GROUPS.map((group) => ({
					group,
					links: DOC_PAGES.filter((p) => p.group === group).map((p) => ({
						title: p.title,
						href: docHref(p.slug)
					}))
				}))
	);

	// Same active-link rule as the design system docs: aria-current does the
	// visual work, so screen readers get it for free.
	const linkClass = (href: string) =>
		`block rounded-[var(--ra-radius-sm)] px-2 py-1 text-sm transition-colors duration-150 ${
			page.url.pathname === href
				? 'bg-canvas-3 font-semibold text-ink-hi'
				: 'text-ink-lo hover:bg-canvas-3 hover:text-ink-hi'
		}`;

	const bookClass = (active: boolean) =>
		`rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-semibold tracking-widest uppercase transition-colors duration-150 ${
			active ? 'bg-canvas-3 text-ink-hi' : 'text-ink-faint hover:text-ink-hi'
		}`;
</script>

<div class="ra-backdrop font-body min-h-screen">
	<div class="mx-auto flex max-w-6xl flex-col gap-8 px-4 py-8 sm:px-6 lg:flex-row lg:gap-10">
		<aside class="lg:w-56 lg:shrink-0">
			<nav aria-label="Docs" class="lg:sticky lg:top-6">
				<a
					href={developer ? '/docs/developer/' : '/docs/'}
					class="font-display text-ink-hi flex items-baseline gap-2 text-base font-bold tracking-tight"
				>
					<span class="text-torch">RWBY Adventures</span>
					<span class="text-ink-faint text-xs font-semibold tracking-widest uppercase">
						{developer ? 'Developers' : 'Guide'}
					</span>
				</a>
				<div class="mt-3 flex gap-1">
					<a
						href="/docs/"
						aria-current={developer ? undefined : 'true'}
						class={bookClass(!developer)}
					>
						Guide
					</a>
					<a
						href="/docs/developer/"
						aria-current={developer ? 'true' : undefined}
						class={bookClass(developer)}
					>
						Developers
					</a>
				</div>
				{#each groups as { group, links } (group)}
					<div class="mt-5 first:mt-4">
						<h2
							class="text-ink-faint hidden text-xs font-semibold tracking-widest uppercase lg:block"
						>
							{group}
						</h2>
						<ul class="mt-1 flex flex-wrap gap-1 lg:block">
							{#each links as link (link.href)}
								<li>
									<a
										href={link.href}
										aria-current={page.url.pathname === link.href ? 'page' : undefined}
										class={linkClass(link.href)}
									>
										{link.title}
									</a>
								</li>
							{/each}
						</ul>
					</div>
				{/each}
			</nav>
		</aside>
		<div class="min-w-0 flex-1">
			{@render children()}
		</div>
	</div>
</div>
