import { render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import { describe, expect, it } from 'vitest';

import { CardFan } from '../src/lib';

const card = createRawSnippet((name: () => string, i: () => number) => ({
  render: () => `<span data-i="${i()}">${name()}</span>`,
}));

describe('CardFan', () => {
  it('places every card in order, tilted out from the middle', () => {
    const { container } = render(CardFan, {
      props: { items: ['Ruby', 'Weiss', 'Blake', 'Yang'], card },
    });

    const slots = [...container.querySelectorAll<HTMLElement>('.ra-fan-slot')];
    expect(slots.map((s) => s.textContent)).toEqual(['Ruby', 'Weiss', 'Blake', 'Yang']);
    expect(slots.map((s) => s.querySelector('span')!.dataset.i)).toEqual(['0', '1', '2', '3']);
    // Offsets from the middle drive the tilt; deal order drives the delay.
    expect(slots.map((s) => s.style.getPropertyValue('--i'))).toEqual(['-1.5', '-0.5', '0.5', '1.5']);
    expect(slots.map((s) => s.style.getPropertyValue('--n'))).toEqual(['0', '1', '2', '3']);
  });

  it('keeps a lone card upright and centered', () => {
    const { container } = render(CardFan, { props: { items: ['Ruby'], card } });

    expect(container.querySelector<HTMLElement>('.ra-fan-slot')!.style.getPropertyValue('--i')).toBe('0');
  });

  it('takes tilt and drop, and keeps the caller class and style', () => {
    const { container } = render(CardFan, {
      props: {
        items: ['Ruby', 'Weiss'],
        card,
        tilt: 9,
        drop: 4,
        class: 'hero',
        style: '--ra-fan-overlap: 40px',
        'aria-hidden': 'true',
      },
    });

    const fan = container.querySelector<HTMLElement>('.ra-fan')!;
    expect(fan.classList.contains('hero')).toBe(true);
    expect(fan.getAttribute('aria-hidden')).toBe('true');
    expect(fan.style.getPropertyValue('--ra-fan-tilt')).toBe('9deg');
    expect(fan.style.getPropertyValue('--ra-fan-drop')).toBe('4px');
    expect(fan.style.getPropertyValue('--ra-fan-overlap')).toBe('40px');
  });
});
