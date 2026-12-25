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
	import SiteHeader from '#lib/site/SiteHeader.svelte';
	import SiteFooter from '#lib/site/SiteFooter.svelte';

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
		`block rounded-[var(--ra-radius-sm)] px-2 py-2 text-sm lg:py-1 transition-colors duration-150 ${
			page.url.pathname === href
				? 'bg-canvas-3 font-semibold text-ink-hi'
				: 'text-ink-lo hover:bg-canvas-3 hover:text-ink-hi'
		}`;

	// Below lg the page list folds behind one toggle that names the current
	// page, so a phone opens on the content instead of a wall of links.
	let pagesOpen = $state(false);
	const currentTitle = $derived(
		groups.flatMap((g) => g.links).find((link) => link.href === page.url.pathname)?.title ??
			'Contents'
	);
	$effect(() => {
		void page.url.pathname;
		pagesOpen = false;
	});

	const bookClass = (active: boolean) =>
		`rounded-[var(--ra-radius-sm)] px-2 py-1 text-xs font-semibold tracking-widest uppercase transition-colors duration-150 ${
			active ? 'bg-canvas-3 text-ink-hi' : 'text-ink-faint hover:text-ink-hi'
		}`;
</script>

<div class="ra-backdrop font-body min-h-screen">
	<SiteHeader />
	<div
		class="mx-auto flex max-w-6xl flex-col gap-6 px-4 py-6 sm:px-6 lg:flex-row lg:gap-10 lg:py-8"
	>
		<aside class="lg:w-56 lg:shrink-0">
			<nav
				aria-label="Docs"
				class="lg:sticky lg:top-20 lg:max-h-[calc(100dvh-6rem)] lg:overflow-y-auto lg:pb-6"
			>
				<div class="flex gap-1">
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
				<button
					type="button"
					class="border-line bg-surface text-ink-hi mt-3 flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--ra-radius-md)] border px-3 text-left text-sm font-semibold lg:hidden"
					aria-expanded={pagesOpen}
					aria-controls="docs-pages"
					onclick={() => (pagesOpen = !pagesOpen)}
				>
					<span class="min-w-0 truncate">{currentTitle}</span>
					<svg
						class="text-ink-lo h-4 w-4 shrink-0 transition-transform duration-150 motion-reduce:transition-none {pagesOpen
							? 'rotate-180'
							: ''}"
						viewBox="0 0 16 16"
						fill="none"
						aria-hidden="true"
					>
						<path
							d="m4 6 4 4 4-4"
							stroke="currentColor"
							stroke-width="1.6"
							stroke-linecap="round"
							stroke-linejoin="round"
						/>
					</svg>
				</button>
				<div id="docs-pages" class="{pagesOpen ? 'block' : 'hidden'} lg:block">
					{#each groups as { group, links } (group)}
						<div class="mt-4 first:mt-3 lg:mt-5 lg:first:mt-4">
							<h2 class="text-ink-faint text-xs font-semibold tracking-widest uppercase">
								{group}
							</h2>
							<ul class="mt-1">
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
				</div>
			</nav>
		</aside>
		<main id="main" class="min-w-0 flex-1">
			{@render children()}
		</main>
	</div>
	<SiteFooter />
</div>
