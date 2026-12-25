import { fireEvent, render } from '@testing-library/svelte';
import { createRawSnippet, flushSync, tick } from 'svelte';
import { describe, expect, it } from 'vitest';

import { Button, NavBar, TopNav, activeNavHref, navMatches, normalizePath } from '../src/lib';

const brand = createRawSnippet(() => ({ render: () => '<span>RWBY Adventures</span>' }));
const label = createRawSnippet(() => ({ render: () => '<span>Go</span>' }));

const ITEMS = [
  { label: 'Market', href: '/market/' },
  { label: 'Listings', href: '/market/listings/' },
  { label: 'Stats', href: '/stats/' },
  { label: 'Support', href: 'https://discord.gg/x', external: true },
];

describe('nav helpers', () => {
  it('normalizes trailing slashes, queries and hashes', () => {
    expect(normalizePath('/docs/')).toBe('/docs');
    expect(normalizePath('/docs?x=1#top')).toBe('/docs');
    expect(normalizePath('/')).toBe('/');
    expect(normalizePath('')).toBe('/');
  });

  it('matches sections by prefix and the root exactly', () => {
    expect(navMatches('/stats/today/', { label: 'S', href: '/stats/' })).toBe(true);
    expect(navMatches('/statsish/', { label: 'S', href: '/stats/' })).toBe(false);
    expect(navMatches('/stats/', { label: 'H', href: '/' })).toBe(false);
    expect(navMatches('/', { label: 'H', href: '/' })).toBe(true);
    expect(navMatches('/a/b', { label: 'A', href: '/a', match: 'exact' })).toBe(false);
  });

  it('lets the longest match win and never lights external links', () => {
    expect(activeNavHref('/market/listings/42/', ITEMS)).toBe('/market/listings/');
    expect(activeNavHref('/market/', ITEMS)).toBe('/market/');
    expect(activeNavHref('/elsewhere/', ITEMS)).toBeUndefined();
    expect(activeNavHref('https://discord.gg/x', ITEMS)).toBeUndefined();
  });
});

describe('TopNav', () => {
  it('marks the current link in the bar', () => {
    const { container } = render(TopNav, { props: { items: ITEMS, path: '/stats/', brand } });
    const current = container.querySelectorAll('[aria-current="page"]');
    expect(current).toHaveLength(1);
    expect(current[0].textContent).toContain('Stats');
  });

  it('opens external links in a new tab', () => {
    const { container } = render(TopNav, { props: { items: ITEMS, path: '/', brand } });
    const link = container.querySelector<HTMLAnchorElement>('a[href="https://discord.gg/x"]')!;
    expect(link.target).toBe('_blank');
    expect(link.rel).toBe('noreferrer');
  });

  it('toggles the menu and closes it with Escape, focus back on the toggle', async () => {
    const { getByRole, container } = render(TopNav, {
      props: { items: ITEMS, path: '/', brand },
    });
    const toggle = getByRole('button', { name: 'Open menu' });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    await fireEvent.click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    const panel = container.querySelector(`#${toggle.getAttribute('aria-controls')}`);
    expect(panel).not.toBeNull();
    expect(document.documentElement.style.overflow).toBe('hidden');

    await fireEvent.keyDown(window, { key: 'Escape' });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(toggle);
    expect(document.documentElement.style.overflow).toBe('');
  });

  it('closes the menu when a link in it is followed', async () => {
    const { getByRole, container } = render(TopNav, {
      props: { items: ITEMS, path: '/', brand },
    });
    const toggle = getByRole('button', { name: 'Open menu' });
    await fireEvent.click(toggle);
    const panelLink = container.querySelector<HTMLAnchorElement>('.ra-topnav-panel a[href="/stats/"]')!;
    panelLink.addEventListener('click', (event) => event.preventDefault());
    await fireEvent.click(panelLink);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
  });

  it('closes an open menu when the path changes', async () => {
    const { getByRole, rerender } = render(TopNav, {
      props: { items: ITEMS, path: '/', brand, open: true },
    });
    expect(getByRole('button', { name: 'Close menu', expanded: true })).toBeTruthy();
    await rerender({ items: ITEMS, path: '/stats/', brand });
    flushSync();
    expect(getByRole('button', { name: 'Open menu' }).getAttribute('aria-expanded')).toBe('false');
  });

  it('renders a skip link when asked', () => {
    const { getByText } = render(TopNav, {
      props: { items: ITEMS, path: '/', brand, skipTo: '#main' },
    });
    expect(getByText('Skip to content').getAttribute('href')).toBe('#main');
  });
});

describe('NavBar', () => {
  it('labels the landmark and marks one current link', () => {
    const { getByRole, container } = render(NavBar, {
      props: { items: ITEMS, path: '/market/listings/', label: 'Market sections' },
    });
    expect(getByRole('navigation', { name: 'Market sections' })).toBeTruthy();
    const current = container.querySelectorAll('[aria-current="page"]');
    expect(current).toHaveLength(1);
    expect(current[0].getAttribute('href')).toBe('/market/listings/');
  });

  it('follows the path as it changes', async () => {
    const { container, rerender } = render(NavBar, {
      props: { items: ITEMS, path: '/market/', label: 'Sections' },
    });
    await rerender({ items: ITEMS, path: '/stats/', label: 'Sections' });
    await tick();
    expect(container.querySelector('[aria-current="page"]')!.getAttribute('href')).toBe('/stats/');
  });

  it('shows the title and badges', () => {
    const { getByText } = render(NavBar, {
      props: {
        items: [{ label: 'Trades', href: '/t/', badge: 3 }],
        path: '/',
        label: 'Sections',
        orientation: 'vertical',
        title: 'Monitoring',
      },
    });
    expect(getByText('Monitoring')).toBeTruthy();
    expect(getByText('3')).toBeTruthy();
  });
});

describe('Button href', () => {
  it('renders a styled link instead of a button', () => {
    const { getByRole, queryByRole } = render(Button, {
      props: { children: label, href: '/invite', variant: 'ghost' },
    });
    const link = getByRole('link', { name: 'Go' });
    expect(link.getAttribute('href')).toBe('/invite');
    expect(link.className).toContain('ra-btn-ghost');
    expect(queryByRole('button')).toBeNull();
  });
});
