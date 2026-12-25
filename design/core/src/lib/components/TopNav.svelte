<!--
  The site header: brand, primary links and a slot for actions. From md up
  (or lg, see `collapse`) the links sit inline with a torch underline on
  the current one; below it they fold into a menu that drops under the bar.
  The menu closes on Escape, on a link, on the scrim, on navigation and when
  the viewport grows past the breakpoint, and it locks page scroll while
  open.
-->
<script lang="ts">
  import { onMount, type Snippet } from 'svelte';
  import type { HTMLAttributes } from 'svelte/elements';

  import { activeNavHref, type NavItem } from '../nav.js';

  interface Props extends Omit<HTMLAttributes<HTMLElement>, 'children'> {
    items: NavItem[];
    /** Current pathname; the component has no router of its own. */
    path: string;
    /** Brand content (mark and wordmark), wrapped in a link to brandHref. */
    brand: Snippet;
    brandHref?: string;
    /** Accessible name for the brand link when brand is only an image. */
    brandLabel?: string;
    /** Always visible at the right end of the bar, keep it compact. */
    actions?: Snippet;
    /**
     * In the bar only while the links are inline, e.g. the account. Give
     * `menu` its small screen twin.
     */
    wideActions?: Snippet;
    /** Extra content at the foot of the small screen menu, e.g. the account. */
    menu?: Snippet;
    /** Accessible name of the nav landmark. */
    label?: string;
    /** Max width of the bar's content, matching the page container. */
    width?: 'md' | 'lg' | 'xl' | 'full';
    /** Target of a skip link shown on keyboard focus, e.g. "#main". */
    skipTo?: string;
    /** Breakpoint from which the links sit inline instead of in the menu. */
    collapse?: 'md' | 'lg';
    open?: boolean;
  }

  let {
    items,
    path,
    brand,
    brandHref = '/',
    brandLabel,
    actions,
    wideActions,
    menu,
    label = 'Main',
    width = 'lg',
    skipTo,
    collapse = 'md',
    open = $bindable(false),
    class: className,
    ...rest
  }: Props = $props();

  const WIDTHS: Record<NonNullable<Props['width']>, string> = {
    md: 'max-w-5xl',
    lg: 'max-w-6xl',
    xl: 'max-w-7xl',
    full: 'max-w-none',
  };

  // Static class strings per breakpoint, so Tailwind sees every one.
  const BREAKPOINTS = {
    md: { wide: 'hidden md:flex', narrow: 'md:hidden', query: '(min-width: 48rem)' },
    lg: { wide: 'hidden lg:flex', narrow: 'lg:hidden', query: '(min-width: 64rem)' },
  } as const;
  let bp = $derived(BREAKPOINTS[collapse]);

  const uid = $props.id();
  const panelId = `${uid}-menu`;

  let current = $derived(activeNavHref(path, items));
  let scrolled = $state(false);
  let toggle = $state<HTMLButtonElement>();

  function close(refocus = false): void {
    open = false;
    if (refocus) toggle?.focus();
  }

  // A route change closes the menu; the first run only records the path so
  // a menu opened through the binding stays open.
  let seenPath: string | undefined;
  $effect(() => {
    if (seenPath !== undefined && path !== seenPath) open = false;
    seenPath = path;
  });

  // The page behind an open menu must not scroll under the finger.
  $effect(() => {
    if (!open) return;
    const root = document.documentElement;
    const previous = root.style.overflow;
    root.style.overflow = 'hidden';
    return () => {
      root.style.overflow = previous;
    };
  });

  onMount(() => {
    const onScroll = () => (scrolled = window.scrollY > 4);
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });

    // Growing past the breakpoint hides the toggle, so an open menu would
    // be stranded.
    const wide = typeof window.matchMedia === 'function' ? window.matchMedia(bp.query) : null;
    const onWide = (event: MediaQueryListEvent) => {
      if (event.matches) open = false;
    };
    wide?.addEventListener('change', onWide);

    return () => {
      window.removeEventListener('scroll', onScroll);
      wide?.removeEventListener('change', onWide);
    };
  });

  function onKeydown(event: KeyboardEvent): void {
    if (open && event.key === 'Escape') {
      event.preventDefault();
      close(true);
    }
  }

  let headerClass = $derived(
    ['ra-topnav sticky top-0 z-40 font-body', className].filter(Boolean).join(' '),
  );
</script>

<svelte:window onkeydown={onKeydown} />

{#snippet linkBody(item: NavItem)}
  <span>{item.label}</span>
  {#if item.badge !== undefined}
    <span class="ra-topnav-badge font-mono text-[10px] leading-none tabular-nums">{item.badge}</span>
  {/if}
  {#if item.external}
    <svg class="h-3 w-3 shrink-0 opacity-70" viewBox="0 0 12 12" fill="none" aria-hidden="true">
      <path d="M4.5 2.5h5v5M9.5 2.5 3 9" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
    <span class="sr-only">(opens in a new tab)</span>
  {/if}
{/snippet}

<header {...rest} class={headerClass} data-scrolled={scrolled || open ? '' : undefined}>
  <!-- The blur lives on its own layer: backdrop-filter on the header would
       make it the containing block of the fixed scrim. -->
  <div class="ra-topnav-bg" aria-hidden="true"></div>

  {#if skipTo}
    <a
      href={skipTo}
      class="ra-topnav-skip font-display bg-surface-raised text-ink-hi border-line sr-only rounded-[var(--ra-radius-md)] border px-3 py-2 text-sm font-semibold focus:not-sr-only focus:absolute focus:top-2 focus:left-4 focus:z-10"
    >
      Skip to content
    </a>
  {/if}

  <div class="relative mx-auto flex h-14 items-center gap-3 px-4 sm:px-6 {WIDTHS[width]}">
    <a
      href={brandHref}
      aria-label={brandLabel}
      class="ra-topnav-brand flex min-w-0 shrink-0 items-center gap-2 rounded-[var(--ra-radius-sm)] transition duration-150 ease-[var(--ra-ease-out)] hover:brightness-110"
    >
      {@render brand()}
    </a>

    <nav aria-label={label} class="ml-4 h-full {bp.wide}">
      <ul class="flex h-full items-stretch gap-1">
        {#each items as item (item.href)}
          <li class="flex">
            <a
              href={item.href}
              aria-current={item.href === current ? 'page' : undefined}
              target={item.external ? '_blank' : undefined}
              rel={item.external ? 'noreferrer' : undefined}
              class="ra-topnav-link font-display relative flex items-center gap-1.5 px-3 text-sm font-semibold tracking-wide"
            >
              {@render linkBody(item)}
            </a>
          </li>
        {/each}
      </ul>
    </nav>

    <div class="ml-auto flex shrink-0 items-center gap-3">
      {#if wideActions}
        <div class="items-center gap-2 {bp.wide}">{@render wideActions()}</div>
      {/if}
      {#if actions}{@render actions()}{/if}
      <button
        bind:this={toggle}
        type="button"
        class="ra-topnav-toggle text-ink-lo hover:text-ink-hi -mr-2 inline-flex h-11 w-11 cursor-pointer items-center justify-center rounded-[var(--ra-radius-md)] {bp.narrow}"
        aria-expanded={open}
        aria-controls={panelId}
        aria-label={open ? 'Close menu' : 'Open menu'}
        onclick={() => (open = !open)}
      >
        <span class="ra-burger" data-open={open ? '' : undefined} aria-hidden="true">
          <span></span><span></span><span></span>
        </span>
      </button>
    </div>
  </div>

  {#if open}
    <button
      type="button"
      tabindex="-1"
      class="ra-topnav-scrim {bp.narrow}"
      aria-label="Close menu"
      onclick={() => close()}
    ></button>
    <div id={panelId} class="ra-topnav-panel bg-surface border-line {bp.narrow}">
      <nav aria-label={label} class="mx-auto px-3 py-3 sm:px-4 {WIDTHS[width]}">
        <ul class="flex flex-col gap-1">
          {#each items as item (item.href)}
            <li>
              <a
                href={item.href}
                aria-current={item.href === current ? 'page' : undefined}
                target={item.external ? '_blank' : undefined}
                rel={item.external ? 'noreferrer' : undefined}
                class="ra-topnav-item font-display flex min-h-11 items-center gap-2 rounded-[var(--ra-radius-md)] px-3 text-base font-semibold tracking-wide"
                onclick={() => close()}
              >
                {@render linkBody(item)}
              </a>
            </li>
          {/each}
        </ul>
        {#if menu}
          <div class="border-line mt-3 border-t px-1 pt-3">
            {@render menu()}
          </div>
        {/if}
      </nav>
    </div>
  {/if}
</header>

<style>
  .ra-topnav-bg {
    position: absolute;
    inset: 0;
    background: color-mix(in oklab, var(--ra-canvas-0) 78%, transparent);
    backdrop-filter: blur(10px) saturate(1.2);
    border-bottom: 1px solid color-mix(in oklab, var(--ra-line) 55%, transparent);
    transition:
      background-color var(--ra-duration-base) var(--ra-ease-out),
      border-color var(--ra-duration-base) var(--ra-ease-out),
      box-shadow var(--ra-duration-base) var(--ra-ease-out);
  }

  /* Once the page scrolls under it, the bar firms up so links stay legible
     over card art. */
  [data-scrolled] > .ra-topnav-bg {
    background: color-mix(in oklab, var(--ra-canvas-0) 92%, transparent);
    border-bottom-color: var(--ra-line);
    box-shadow: 0 10px 24px -14px color-mix(in oklab, var(--ra-canvas-0) 90%, transparent);
  }

  .ra-topnav-link {
    color: var(--ra-ink-lo);
    transition: color var(--ra-duration-fast) var(--ra-ease-out);
  }

  .ra-topnav-link:hover {
    color: var(--ra-ink-hi);
  }

  .ra-topnav-link::after {
    content: '';
    position: absolute;
    inset: auto 0.75rem -1px;
    height: 2px;
    border-radius: 2px;
    background: var(--ra-torch);
    box-shadow: 0 0 10px 0 color-mix(in oklab, var(--ra-torch) 55%, transparent);
    transform: scaleX(0);
    transition: transform var(--ra-duration-base) var(--ra-ease-out);
  }

  .ra-topnav-link:hover::after {
    transform: scaleX(0.35);
    opacity: 0.6;
  }

  .ra-topnav-link[aria-current='page'] {
    color: var(--ra-torch-bright);
  }

  .ra-topnav-link[aria-current='page']::after {
    transform: scaleX(1);
    opacity: 1;
  }

  .ra-topnav-badge {
    padding: 3px 5px;
    border-radius: 999px;
    color: var(--ra-canvas-0);
    background: var(--ra-torch);
  }

  /* Three bars that fold into a cross. */
  .ra-burger {
    position: relative;
    display: block;
    width: 18px;
    height: 12px;
  }

  .ra-burger > span {
    position: absolute;
    left: 0;
    width: 100%;
    height: 2px;
    border-radius: 2px;
    background: currentColor;
    transition:
      transform var(--ra-duration-base) var(--ra-ease-out),
      opacity var(--ra-duration-fast) var(--ra-ease-out);
  }

  .ra-burger > span:nth-child(1) {
    top: 0;
  }

  .ra-burger > span:nth-child(2) {
    top: 5px;
  }

  .ra-burger > span:nth-child(3) {
    top: 10px;
  }

  .ra-burger[data-open] > span:nth-child(1) {
    transform: translateY(5px) rotate(45deg);
  }

  .ra-burger[data-open] > span:nth-child(2) {
    opacity: 0;
  }

  .ra-burger[data-open] > span:nth-child(3) {
    transform: translateY(-5px) rotate(-45deg);
  }

  .ra-topnav-scrim {
    position: fixed;
    inset: 3.5rem 0 0;
    border: 0;
    background: color-mix(in oklab, var(--ra-canvas-0) 65%, transparent);
    animation: ra-topnav-fade var(--ra-duration-base) var(--ra-ease-out);
  }

  .ra-topnav-panel {
    position: absolute;
    top: 100%;
    left: 0;
    right: 0;
    max-height: calc(100dvh - 3.5rem);
    overflow-y: auto;
    overscroll-behavior: contain;
    border-bottom-width: 1px;
    box-shadow: 0 18px 32px -18px color-mix(in oklab, var(--ra-canvas-0) 95%, transparent);
    animation: ra-topnav-drop var(--ra-duration-base) var(--ra-ease-out);
  }

  .ra-topnav-item {
    color: var(--ra-ink);
    transition:
      background-color var(--ra-duration-fast) var(--ra-ease-out),
      color var(--ra-duration-fast) var(--ra-ease-out);
  }

  .ra-topnav-item:hover {
    color: var(--ra-ink-hi);
    background: var(--ra-surface-raised);
  }

  .ra-topnav-item[aria-current='page'] {
    color: var(--ra-torch-bright);
    background: color-mix(in oklab, var(--ra-torch) 14%, transparent);
    box-shadow: inset 3px 0 0 var(--ra-torch);
  }

  @keyframes ra-topnav-fade {
    from {
      opacity: 0;
    }
  }

  @keyframes ra-topnav-drop {
    from {
      opacity: 0;
      transform: translateY(-6px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .ra-topnav-bg,
    .ra-topnav-link,
    .ra-topnav-link::after,
    .ra-topnav-item,
    .ra-burger > span {
      transition: none;
    }

    .ra-topnav-scrim,
    .ra-topnav-panel {
      animation: none;
    }
  }
</style>
