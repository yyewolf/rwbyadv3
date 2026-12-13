import { render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it, vi } from 'vitest';

import { Button, RarityBadge } from '../src/lib';

const children = createRawSnippet(() => ({ render: () => 'Press me' }));

describe('Button', () => {
  it('keeps rarity buttons dark at rest and wires glow for hover', () => {
    const { getByRole } = render(Button, {
      props: { variant: 'danger', rarity: 4, children },
    });

    const button = getByRole('button', { name: 'Press me' });

    expect(button.className).toContain('ra-btn-danger');
    expect(button.className).toContain('ra-btn-rarity');
    const style = button.getAttribute('style') ?? '';
    expect(style).toContain('border-color: var(--ra-rarity-legendary)');
    expect(style).toContain('--ra-btn-glow: var(--ra-rarity-legendary-glow)');
    // Idle buttons never glow; only the hover rule applies the wired glow.
    expect(style).not.toContain('box-shadow');
  });

  it('defaults to a primary md button of type button', () => {
    const { getByRole } = render(Button, { props: { children } });

    const button = getByRole('button', { name: 'Press me' });

    expect(button.className).toContain('ra-btn-primary');
    expect(button.className).toContain('ra-btn-md');
    expect(button.getAttribute('type')).toBe('button');
    expect(button.className).toContain('font-display');
  });

  it('omits rarity styling when no rarity is passed', () => {
    const { getByRole } = render(Button, {
      props: { variant: 'ghost', children },
    });

    const button = getByRole('button', { name: 'Press me' });

    expect(button.className).toContain('ra-btn-ghost');
    const style = button.getAttribute('style') ?? '';
    expect(style).not.toContain('--ra-undefined');
    expect(style).not.toContain('var(null)');
    // Ghost sits on the canvas surface with a quiet ink/line palette.
    expect(style).toContain('--ra-surface');
    expect(style).toContain('--ra-line');
    expect(style).not.toContain('--ra-btn-glow');
  });

  it('submits forms when type=submit', () => {
    const { getByRole } = render(Button, {
      props: { type: 'submit', children },
    });

    expect(getByRole('button', { name: 'Press me' }).getAttribute('type')).toBe(
      'submit',
    );
  });

  it('forwards the onclick handler to the root button element', async () => {
    const onclick = vi.fn();
    const { getByRole } = render(Button, {
      props: { children, onclick },
    });

    getByRole('button', { name: 'Press me' }).dispatchEvent(
      new MouseEvent('click', { bubbles: true }),
    );
    await tick();

    expect(onclick).toHaveBeenCalledTimes(1);
    expect(onclick.mock.calls[0][0]).toBeInstanceOf(MouseEvent);
  });

  it('gives disabled buttons a visual state and drops hover feedback', () => {
    const { getByRole } = render(Button, {
      props: { children, disabled: true },
    });
    const cls = getByRole('button', { name: 'Press me' }).className;

    expect(cls).toContain('disabled:opacity-45');
    expect(cls).toContain('disabled:cursor-not-allowed');
    expect(cls).toContain('enabled:hover:brightness-110');
    expect(cls).not.toMatch(/(^| )hover:brightness-110/);
  });

  it('maps sizes to the pinned type-scale utilities', () => {
    const { getByRole } = render(Button, {
      props: { size: 'lg', children },
    });

    const button = getByRole('button', { name: 'Press me' });

    expect(button.className).toContain('ra-btn-lg');
    expect(button.className).toContain('text-base');
    expect(button.className).toContain('py-2.5');
  });
});

describe('RarityBadge', () => {
  it('labels character tier 3 as Very Rare', () => {
    const { getByText } = render(RarityBadge, { props: { rarity: 3 } });

    const badge = getByText('Very Rare');

    expect(badge.className).toContain('ra-badge');
    const style = badge.getAttribute('style') ?? '';
    expect(style).toContain('--ra-rarity-very-rare-bright');
    expect(style).toContain(
      'color-mix(in oklab, var(--ra-rarity-very-rare-dim) 60%, transparent)',
    );
    // Badges carry identity through tier color, not blur.
    expect(style).not.toContain('-glow');
  });

  it('labels Grimm tiers through the grimm namespace', () => {
    const { getByText } = render(RarityBadge, {
      props: { rarity: 0, grimm: true },
    });

    const badge = getByText('Normal');

    expect(badge.className).toContain('ra-badge-grimm');
    const style = badge.getAttribute('style') ?? '';
    expect(style).toContain('--ra-grimm-normal-bright');
    expect(style).toContain('--ra-grimm-normal-dim');
  });

  it('labels Bloody with legible ink instead of the near-black ramp', () => {
    const { getByText } = render(RarityBadge, {
      props: { rarity: 5, grimm: true },
    });

    const badge = getByText('Bloody');

    const style = badge.getAttribute('style') ?? '';
    expect(style).toContain('--ra-ink-hi');
    expect(style).not.toContain('--ra-grimm-bloody-bright');
  });
});
