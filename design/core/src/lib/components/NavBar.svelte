<!--
  Section navigation under the site header: Market's Home / Listings /
  Auctions, the admin sections. Links, not tabs (Tabs switches panels in
  place; NavBar changes the URL). Horizontal bars scroll sideways on small
  screens with faded edges where more links hide, and keep the current link
  in view. `responsive` is a sideways bar below md and a sidebar list from
  md up.
-->
<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  import { activeNavHref, type NavItem } from '../nav.js';

  interface Props extends Omit<HTMLAttributes<HTMLElement>, 'children'> {
    items: NavItem[];
    /** Current pathname; the component has no router of its own. */
    path: string;
    /** Accessible name of the nav landmark, e.g. "Market sections". */
    label: string;
    orientation?: 'horizontal' | 'vertical' | 'responsive';
    /** Heading over a vertical list (hidden while horizontal). */
    title?: string;
    /** Content at the end of a horizontal bar, e.g. a search field. */
    trailing?: Snippet;
  }

  let {
    items,
    path,
    label,
    orientation = 'horizontal',
    title,
    trailing,
    class: className,
    ...rest
  }: Props = $props();

  let current = $derived(activeNavHref(path, items));

  let scroller = $state<HTMLUListElement>();
  let fadeStart = $state(false);
  let fadeEnd = $state(false);

  // Fades mark the edges that hide links; a sidebar never scrolls sideways,
  // so both stay off there.
  function measure(): void {
    if (!scroller) return;
    const { scrollLeft, scrollWidth, clientWidth } = scroller;
    const overflow = scrollWidth - clientWidth > 1;
    fadeStart = overflow && scrollLeft > 1;
    fadeEnd = overflow && scrollLeft < scrollWidth - clientWidth - 1;
  }

  // Bring the current link into view by scrolling the bar itself, never the
  // page (scrollIntoView would also move the window).
  function revealCurrent(): void {
    if (!scroller) return;
    const link = scroller.querySelector<HTMLElement>('[aria-current="page"]');
    if (!link || scroller.scrollWidth <= scroller.clientWidth) return;
    const target = link.offsetLeft - (scroller.clientWidth - link.offsetWidth) / 2;
    scroller.scrollLeft = Math.max(0, target);
    measure();
  }

  $effect(() => {
    void current;
    tick().then(revealCurrent);
  });

  onMount(() => {
    measure();
    if (typeof ResizeObserver !== 'function' || !scroller) return;
    const observer = new ResizeObserver(measure);
    observer.observe(scroller);
    return () => observer.disconnect();
  });

  const ROOT: Record<NonNullable<Props['orientation']>, string> = {
    horizontal: 'ra-navbar-h flex items-center gap-3',
    vertical: 'ra-navbar-v flex flex-col',
    responsive: 'ra-navbar-r flex items-center gap-3 md:flex-col md:items-stretch md:gap-0',
  };

  const LIST: Record<NonNullable<Props['orientation']>, string> = {
    horizontal: 'ra-navbar-list flex min-w-0 flex-1 gap-1 overflow-x-auto',
    vertical: 'ra-navbar-list flex flex-col gap-0.5',
    responsive:
      'ra-navbar-list flex min-w-0 flex-1 gap-1 overflow-x-auto md:flex-none md:flex-col md:gap-0.5 md:overflow-visible',
  };

  const TITLE: Record<NonNullable<Props['orientation']>, string> = {
    horizontal: 'sr-only',
    vertical: 'block',
    responsive: 'sr-only md:not-sr-only md:block',
  };

  let rootClass = $derived(['ra-navbar', ROOT[orientation], className].filter(Boolean).join(' '));
</script>

<nav {...rest} aria-label={label} class={rootClass}>
  {#if title}
    <span
      class="ra-navbar-title font-display text-torch px-2.5 pb-2 text-xs font-bold tracking-widest uppercase {TITLE[
        orientation
      ]}"
    >
      {title}
    </span>
  {/if}
  <div
    class="ra-navbar-track relative min-w-0 flex-1"
    data-fade-start={fadeStart ? '' : undefined}
    data-fade-end={fadeEnd ? '' : undefined}
  >
    <ul bind:this={scroller} class={LIST[orientation]} onscroll={measure}>
      {#each items as item (item.href)}
        <li class="shrink-0">
          <a
            href={item.href}
            aria-current={item.href === current ? 'page' : undefined}
            target={item.external ? '_blank' : undefined}
            rel={item.external ? 'noreferrer' : undefined}
            class="ra-navbar-link font-display flex min-h-9 items-center gap-2 rounded-[var(--ra-radius-md)] px-3 text-sm font-semibold whitespace-nowrap"
          >
            <span class="min-w-0 truncate">{item.label}</span>
            {#if item.badge !== undefined}
              <span class="ra-navbar-badge font-mono text-[10px] leading-none tabular-nums">{item.badge}</span>
            {/if}
            {#if item.external}
              <svg class="h-3 w-3 shrink-0 opacity-70" viewBox="0 0 12 12" fill="none" aria-hidden="true">
                <path d="M4.5 2.5h5v5M9.5 2.5 3 9" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
              <span class="sr-only">(opens in a new tab)</span>
            {/if}
          </a>
        </li>
      {/each}
    </ul>
  </div>
  {#if trailing}
    <div class="ra-navbar-trailing shrink-0">{@render trailing()}</div>
  {/if}
</nav>

<style>
  .ra-navbar-list {
    scrollbar-width: none;
    scroll-behavior: smooth;
  }

  .ra-navbar-list::-webkit-scrollbar {
    display: none;
  }

  /* Edge fades: a mask, so they work over any backdrop. */
  .ra-navbar-track[data-fade-start] .ra-navbar-list {
    mask-image: linear-gradient(90deg, transparent, #000 2rem);
  }

  .ra-navbar-track[data-fade-end] .ra-navbar-list {
    mask-image: linear-gradient(90deg, #000 calc(100% - 2rem), transparent);
  }

  .ra-navbar-track[data-fade-start][data-fade-end] .ra-navbar-list {
    mask-image: linear-gradient(90deg, transparent, #000 2rem, #000 calc(100% - 2rem), transparent);
  }

  .ra-navbar-link {
    color: var(--ra-ink-lo);
    transition:
      background-color var(--ra-duration-fast) var(--ra-ease-out),
      color var(--ra-duration-fast) var(--ra-ease-out);
  }

  .ra-navbar-link:hover {
    color: var(--ra-ink-hi);
    background: var(--ra-surface-raised);
  }

  .ra-navbar-link[aria-current='page'] {
    color: var(--ra-torch-bright);
    background: color-mix(in oklab, var(--ra-torch) 14%, transparent);
    box-shadow: inset 0 0 0 1px color-mix(in oklab, var(--ra-torch) 30%, transparent);
  }

  /* Focus rings would be clipped by the scrolling list; draw them inside. */
  .ra-navbar-link:focus-visible {
    outline-offset: -2px;
  }

  .ra-navbar-badge {
    padding: 3px 5px;
    border-radius: 999px;
    color: var(--ra-canvas-0);
    background: var(--ra-torch);
  }

  @media (prefers-reduced-motion: reduce) {
    .ra-navbar-list {
      scroll-behavior: auto;
    }

    .ra-navbar-link {
      transition: none;
    }
  }
</style>
