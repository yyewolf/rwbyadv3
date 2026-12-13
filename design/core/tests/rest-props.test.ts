import { render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it } from 'vitest';

import { Button, ProgressBar, StatBlock } from '../src/lib';

const children = createRawSnippet(() => ({ render: () => 'Press me' }));

describe('rest props', () => {
  it('spreads id, data-* and aria-* onto the Button root and merges class', () => {
    const { getByRole } = render(Button, {
      props: {
        children,
        id: 'buy-btn',
        'data-testid': 'buy-button',
        'aria-label': 'Buy card',
        class: 'extra-class',
      },
    });

    const button = getByRole('button', { name: 'Buy card' });
    expect(button.id).toBe('buy-btn');
    expect(button.getAttribute('data-testid')).toBe('buy-button');
    // Merged, not replaced: the component's own classes survive.
    expect(button.className).toContain('ra-btn');
    expect(button.className).toContain('ra-btn-primary');
    expect(button.className).toContain('extra-class');
  });

  it('spreads style and forwards it next to the Button variant style', () => {
    const { getByRole } = render(Button, {
      props: { children, style: 'letter-spacing: 0.2em;' },
    });

    const style = getByRole('button', { name: 'Press me' }).getAttribute('style') ?? '';
    expect(style).toContain('--ra-torch-bright');
    expect(style).toContain('letter-spacing: 0.2em');
  });

  it('labels ProgressBar through rest aria-label', () => {
    const { container } = render(ProgressBar, {
      props: { value: 10, max: 100, 'aria-label': 'Health points' },
    });

    expect(
      container.querySelector('[role="progressbar"]')!.getAttribute('aria-label'),
    ).toBe('Health points');
  });

  it('labels ProgressBar through rest aria-labelledby', () => {
    const { container } = render(ProgressBar, {
      props: { value: 10, max: 100, 'aria-labelledby': 'hp-label' },
    });

    expect(
      container.querySelector('[role="progressbar"]')!.getAttribute('aria-labelledby'),
    ).toBe('hp-label');
  });

  it('prefers the ariaLabel prop over a rest aria-label', () => {
    const { container } = render(ProgressBar, {
      props: { value: 10, max: 100, ariaLabel: 'From prop', 'aria-label': 'From rest' },
    });

    expect(
      container.querySelector('[role="progressbar"]')!.getAttribute('aria-label'),
    ).toBe('From prop');
  });

  it('spreads rest props and merges class on StatBlock', () => {
    const { container } = render(StatBlock, {
      props: {
        label: 'HP',
        value: 42,
        id: 'hp-stat',
        'data-tune': 'aura',
        class: 'extra-class',
      },
    });

    const root = container.querySelector('.ra-statblock')!;
    expect(root.id).toBe('hp-stat');
    expect(root.getAttribute('data-tune')).toBe('aura');
    expect(root.className).toContain('ra-statblock');
    expect(root.className).toContain('extra-class');
  });
});
