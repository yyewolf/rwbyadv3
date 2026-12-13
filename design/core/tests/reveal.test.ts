import { fireEvent, render } from '@testing-library/svelte';
import { tick } from 'svelte';
import { describe, expect, it, vi } from 'vitest';

import { CardReveal } from '../src/lib';

const CARD = { icon: '🌹', name: 'Ruby Rose', rarity: 4, level: 42, iv: 98 };

describe('CardReveal', () => {
  it('starts face down as a button that names the action, not the card', () => {
    const { getByRole, container } = render(CardReveal, { props: { ...CARD } });

    const trigger = getByRole('button', { name: 'Reveal card' });
    expect(trigger.tagName).toBe('BUTTON');
    expect(trigger.getAttribute('type')).toBe('button');
    expect(container.querySelector('.ra-reveal-open')).toBeNull();
  });

  it('flips open on click, fires onreveal once and stops being a button', async () => {
    const onreveal = vi.fn();
    const { getByRole, queryByRole, container } = render(CardReveal, {
      props: { ...CARD, onreveal },
    });

    await fireEvent.click(getByRole('button', { name: 'Reveal card' }));
    await tick();

    expect(container.querySelector('.ra-reveal-open')).not.toBeNull();
    expect(onreveal).toHaveBeenCalledTimes(1);
    expect(queryByRole('button')).toBeNull();

    await fireEvent.click(container.querySelector('.ra-reveal')!);
    expect(onreveal).toHaveBeenCalledTimes(1);
  });

  it('renders open when revealed is passed in, without firing onreveal', () => {
    const onreveal = vi.fn();
    const { container } = render(CardReveal, {
      props: { ...CARD, revealed: true, onreveal },
    });

    expect(container.querySelector('.ra-reveal-open')).not.toBeNull();
    expect(onreveal).not.toHaveBeenCalled();
  });

  it('hands the tier color to the reveal flare', () => {
    const { container } = render(CardReveal, { props: { ...CARD } });

    const style = container.querySelector('.ra-reveal')!.getAttribute('style') ?? '';
    expect(style).toContain('--ra-reveal-color: var(--ra-rarity-legendary)');
  });

  it('keeps the face-down card from exposing its name', () => {
    const { container } = render(CardReveal, { props: { ...CARD } });

    expect(container.querySelector('.ra-reveal-front')!.getAttribute('aria-hidden')).toBe('true');
  });
});
