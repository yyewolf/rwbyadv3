import { tick } from 'svelte';
import { render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it } from 'vitest';

import { GameCard, Panel } from '../src/lib';

const children = createRawSnippet(() => ({ render: () => 'Panel body' }));
const header = createRawSnippet(() => ({ render: () => 'Quest Log' }));

describe('GameCard', () => {
  it('renders icon paths as images', () => {
    const { container } = render(GameCard, {
      props: { icon: '/favicon.svg', name: 'Ruby Rose', rarity: 1 },
    });

    const iconBox = container.querySelector('.ra-card-icon')!;
    const img = iconBox.querySelector('img');
    expect(img).not.toBeNull();
    expect(img!.getAttribute('src')).toBe('/favicon.svg');
    expect(img!.getAttribute('alt')).toBe('');
    expect(iconBox.textContent).not.toContain('/favicon.svg');
  });

  it('offers the 2x thumbnail to hidpi screens for card icons', () => {
    const md = render(GameCard, {
      props: { icon: '/cdn/cards/ruby/icon.webp?v=2', name: 'Ruby Rose', rarity: 1 },
    });

    const img = md.container.querySelector('img')!;
    expect(img.getAttribute('srcset')).toBe(
      '/cdn/cards/ruby/icon.webp?v=2 128w, /cdn/cards/ruby/icon@2x.webp?v=2 256w',
    );
    expect(img.getAttribute('sizes')).toBe('172px');

    // The small card's art window is exactly one thumbnail wide, so a 1x
    // screen keeps the plain icon.
    const sm = render(GameCard, {
      props: { icon: '/cdn/cards/ruby/icon.webp?v=2', name: 'Ruby Rose', rarity: 1, size: 'sm' },
    });
    expect(sm.container.querySelector('img')!.getAttribute('sizes')).toBe('128px');
  });

  it('keeps other icons free of the thumbnail srcset', () => {
    const { container } = render(GameCard, {
      props: { icon: '/art.webp', name: 'Ruby Rose', rarity: 1 },
    });

    const img = container.querySelector('img')!;
    expect(img.getAttribute('srcset')).toBeNull();
    expect(img.getAttribute('sizes')).toBeNull();
  });

  it('marks cutout art and hands the tier color to its rim', () => {
    const { container } = render(GameCard, {
      props: { icon: '/art.webp', name: 'Ruby Rose', rarity: 2, cutout: true },
    });

    const art = container.querySelector<HTMLElement>('.ra-card-art')!;
    expect(art.getAttribute('style')).toContain('--ra-card-tier: var(--ra-rarity-rare)');
    expect(art.querySelector('img')!.classList.contains('ra-card-cutout')).toBe(true);
  });

  it('leaves plain art without the cutout treatment', () => {
    const { container } = render(GameCard, {
      props: { icon: '/icon.webp', name: 'Ruby Rose', rarity: 2 },
    });

    expect(container.querySelector('img')!.classList.contains('ra-card-cutout')).toBe(false);
  });

  it('renders emoji icons as text', () => {
    const { container } = render(GameCard, {
      props: { icon: '🔥', name: 'Ruby Rose', rarity: 1 },
    });

    const iconBox = container.querySelector('.ra-card-icon')!;
    expect(iconBox.querySelector('img')).toBeNull();
    expect(iconBox.textContent).toContain('🔥');
  });

  it('renders a legendary frame and holo shimmer for rarity 4', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 4, iv: 98.5 },
    });

    const card = container.querySelector('.ra-card');
    expect(card).not.toBeNull();
    const style = card!.getAttribute('style') ?? '';
    expect(style).toContain('--ra-rarity-legendary');
    expect(style).toContain('var(--ra-rarity-legendary-frame)');
    expect(style).toContain('box-shadow: var(--ra-rarity-legendary-glow)');
    expect(container.querySelector('.ra-holo')).not.toBeNull();
  });

  it('renders no holo overlay for a plain common card', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌱', name: 'Beacon Recruit', rarity: 0, holo: false },
    });

    expect(container.querySelector('.ra-holo')).toBeNull();
  });

  it('renders the holo overlay whenever the holo flag is set', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌱', name: 'Beacon Recruit', rarity: 0, holo: true },
    });

    expect(container.querySelector('.ra-holo')).not.toBeNull();
  });

  it('consumes grimm treatment tokens for grimm cards', () => {
    const { container } = render(GameCard, {
      props: { icon: '🐺', name: 'Beowolf', rarity: 0, grimm: true },
    });

    const style = container.querySelector('.ra-card')!.getAttribute('style') ?? '';
    expect(style).toContain('var(--ra-grimm-normal-frame)');
    expect(style).toContain('var(--ra-grimm-normal-glow)');
  });

  it('sets the name in the display font', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1 },
    });

    expect(container.querySelector('.ra-card-name')!.className).toContain(
      'font-display',
    );
  });

  it('renders iv and level in a mono stat row', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, iv: 98.5, level: 42 },
    });

    const stats = container.querySelector('.ra-card-stats');
    expect(stats).not.toBeNull();
    expect(stats!.className).toContain('font-mono');
    expect(stats!.textContent).toContain('IV 98.5%');
    expect(stats!.textContent).toContain('LV 42');
  });

  it('shows the trained EV with two decimals when the card has some', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, iv: 98.5, ev: 6.4 },
    });

    const stats = container.querySelector('.ra-card-stats')!;
    expect(stats.textContent).toContain('IV 98.5%');
    expect(stats.textContent).toContain('EV +6.40');
  });

  it('hides the EV when the card has none', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, iv: 98.5, ev: 0 },
    });

    expect(container.querySelector('.ra-card-stats')!.textContent).not.toContain('EV');
  });

  it('rounds a precise server iv to one decimal', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, iv: 21.04781503822545 },
    });

    const stats = container.querySelector('.ra-card-stats')!;
    expect(stats.textContent).toContain('IV 21.0%');
  });

  it('keeps the level whole and wraps the EV under the IV when space runs out', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, iv: 98.5, ev: 12.5, level: 100 },
    });

    const stats = container.querySelector('.ra-card-stats')!;
    expect(stats.className).toContain('overflow-hidden');
    expect(stats.querySelector('.truncate')).toBeNull();
    const [level, value] = stats.children;
    expect(level.textContent).toBe('LV 100');
    expect(level.className).toContain('shrink-0');
    expect(value.className).toContain('flex-wrap');
  });

  it('renders header and footer snippets inside the card frame', () => {
    const header = createRawSnippet(() => ({ render: () => 'Rarity badge' }));
    const footer = createRawSnippet(() => ({ render: () => 'Buy now' }));
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, header, footer },
    });

    expect(container.querySelector('.ra-card-header')!.textContent).toBe('Rarity badge');
    expect(container.querySelector('.ra-card-footer')!.textContent).toBe('Buy now');
    // The snippets stay inside the bordered card, not outside it.
    expect(container.querySelector('.ra-card')!.contains(container.querySelector('.ra-card-header')!)).toBe(true);
    expect(container.querySelector('.ra-card')!.contains(container.querySelector('.ra-card-footer')!)).toBe(true);
  });

  it('omits the stat row when neither iv nor level is provided', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1 },
    });

    expect(container.querySelector('.ra-card-stats')).toBeNull();
  });

  it('maps sizes to pinned classes', () => {
    const { container } = render(GameCard, {
      props: { icon: '🌹', name: 'Ruby Rose', rarity: 1, size: 'lg' },
    });

    const card = container.querySelector('.ra-card')!;
    expect(card.className).toContain('ra-card-lg');
    expect(card.className).toContain('text-lg');
  });

  describe('holo pointer tracking', () => {
    const stubRect = (card: Element) => {
      card.getBoundingClientRect = () =>
        ({
          left: 0,
          top: 0,
          width: 100,
          height: 100,
        }) as DOMRect;
    };

    const firePointer = (
      card: Element,
      type: string,
      x: number,
      y: number,
      pointerType = 'mouse',
    ) => {
      card.dispatchEvent(
        new PointerEvent(type, { clientX: x, clientY: y, pointerType, bubbles: true }),
      );
    };

    it('tilts the holo card and moves the sheen with the pointer', async () => {
      const { container } = render(GameCard, {
        props: { icon: '🌹', name: 'Ruby Rose', rarity: 4 },
      });

      const card = container.querySelector('.ra-card')!;
      stubRect(card);
      firePointer(card, 'pointermove', 75, 25);
      await tick();

      const style = card.getAttribute('style') ?? '';
      expect(style).toContain('--holo-x: 75%');
      expect(style).toContain('--holo-y: 25%');
      expect(style).toContain('--tilt-rot-x: 3deg');
      expect(style).toContain('--tilt-rot-y: 3deg');
    });

    it('resets tilt and sheen when the pointer leaves', async () => {
      const { container } = render(GameCard, {
        props: { icon: '🌹', name: 'Ruby Rose', rarity: 4 },
      });

      const card = container.querySelector('.ra-card')!;
      stubRect(card);
      firePointer(card, 'pointermove', 75, 25);
      await tick();
      firePointer(card, 'pointerleave', 0, 0);
      await tick();

      const style = card.getAttribute('style') ?? '';
      expect(style).not.toContain('--holo-x');
      expect(style).not.toContain('--tilt-rot');
    });

    it('ignores touch pointers', async () => {
      const { container } = render(GameCard, {
        props: { icon: '🌹', name: 'Ruby Rose', rarity: 4 },
      });

      const card = container.querySelector('.ra-card')!;
      stubRect(card);
      firePointer(card, 'pointermove', 75, 25, 'touch');
      await tick();

      expect(card.getAttribute('style') ?? '').not.toContain('--holo-x');
    });

    it('never tracks pointers on non-holo cards', async () => {
      const { container } = render(GameCard, {
        props: { icon: '🌱', name: 'Beacon Recruit', rarity: 0, holo: false },
      });

      const card = container.querySelector('.ra-card')!;
      stubRect(card);
      firePointer(card, 'pointermove', 75, 25);
      await tick();

      expect(card.getAttribute('style') ?? '').not.toContain('--holo-x');
      expect(card.getAttribute('style') ?? '').not.toContain('--tilt-rot');
    });
  });
});

describe('Panel', () => {
  it('defaults to a stone panel using the primitives texture class', () => {
    const { container } = render(Panel, { props: { children } });

    const panel = container.querySelector('.ra-panel')!;
    expect(panel.className).toContain('ra-panel-stone');
  });

  it('renders the parchment inset with parchment bg and ink text', () => {
    const { container } = render(Panel, {
      props: { variant: 'parchment', children },
    });

    const panel = container.querySelector('.ra-panel')!;
    expect(panel.className).toContain('ra-panel-parchment');
    const style = panel.getAttribute('style') ?? '';
    expect(style).toContain('background-color: var(--ra-parchment)');
    expect(style).toContain('color: var(--ra-parchment-ink)');
  });

  it('renders void as a canvas-0 inset', () => {
    const { container } = render(Panel, {
      props: { variant: 'void', children },
    });

    const panel = container.querySelector('.ra-panel')!;
    expect(panel.className).toContain('ra-panel-void');
    expect(panel.getAttribute('style')).toContain(
      'background-color: var(--ra-canvas-0)',
    );
  });

  it('draws an embed-style rarity bar with a soft tier-tinted shadow when rarity is set', () => {
    const { container } = render(Panel, { props: { rarity: 2, children } });

    const style = container.querySelector('.ra-panel')!.getAttribute('style') ?? '';
    expect(style).toContain('border-left: 4px solid var(--ra-rarity-rare)');
    // Panels keep the embed identity but never the full card glow.
    expect(style).toContain('color-mix(in oklab, var(--ra-rarity-rare-dim)');
    expect(style).not.toContain('var(--ra-rarity-rare-glow)');
  });

  it('renders the header snippet above children', () => {
    const { getByText } = render(Panel, { props: { header, children } });

    expect(getByText('Quest Log')).not.toBeNull();
    expect(getByText('Panel body')).not.toBeNull();
  });
});
