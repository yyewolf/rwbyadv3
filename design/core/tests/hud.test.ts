import { render } from '@testing-library/svelte';
import { describe, expect, it } from 'vitest';

import { LienAmount, ProgressBar, StatBlock } from '../src/lib';

describe('ProgressBar', () => {
  it('omits the aria-value* attributes when max is zero', () => {
    const { container } = render(ProgressBar, {
      props: { value: 0, max: 0 },
    });

    const track = container.querySelector('[role="progressbar"]')!;
    expect(track).not.toBeNull();
    expect(track.hasAttribute('aria-valuemin')).toBe(false);
    expect(track.hasAttribute('aria-valuemax')).toBe(false);
    expect(track.hasAttribute('aria-valuenow')).toBe(false);
  });

  it('omits the aria-value* attributes when max is negative', () => {
    const { container } = render(ProgressBar, {
      props: { value: 5, max: -1 },
    });

    const track = container.querySelector('[role="progressbar"]')!;
    expect(track.hasAttribute('aria-valuemax')).toBe(false);
  });

  it('applies the optional ariaLabel as aria-label', () => {
    const { container } = render(ProgressBar, {
      props: { value: 50, max: 100, ariaLabel: 'Health' },
    });

    const track = container.querySelector('[role="progressbar"]')!;
    expect(track.getAttribute('aria-label')).toBe('Health');
  });

  it('omits aria-label when none is provided', () => {
    const { container } = render(ProgressBar, {
      props: { value: 50, max: 100 },
    });

    const track = container.querySelector('[role="progressbar"]')!;
    expect(track.hasAttribute('aria-label')).toBe(false);
  });

  it('clamps values above max to 100% width', () => {
    const { container } = render(ProgressBar, {
      props: { value: 120, max: 100 },
    });

    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain('width: 100%');
  });

  it('clamps negative values to 0% width', () => {
    const { container } = render(ProgressBar, {
      props: { value: -5, max: 100 },
    });

    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain('width: 0%');
    expect(fill.getAttribute('style')).not.toContain('width: -');
  });

  it('renders a fractional fill from value/max', () => {
    const { container } = render(ProgressBar, {
      props: { value: 75, max: 100 },
    });

    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain('width: 75%');
  });

  it('fills the default health variant with team red on a canvas-0 track', () => {
    const { container } = render(ProgressBar, {
      props: { value: 50, max: 100 },
    });

    expect(container.querySelector('.ra-progressbar-health')).not.toBeNull();
    const track = container.querySelector('.ra-progressbar')!;
    expect(track.getAttribute('style')).toContain(
      'background-color: var(--ra-canvas-0)',
    );
    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain(
      'background-color: var(--ra-team-red)',
    );
  });

  it('fills the lien variant with torch', () => {
    const { container } = render(ProgressBar, {
      props: { value: 50, max: 100, variant: 'lien' },
    });

    expect(container.querySelector('.ra-progressbar-lien')).not.toBeNull();
    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain(
      'background-color: var(--ra-torch)',
    );
  });

  it('fills the xp variant with grimm sparse bright', () => {
    const { container } = render(ProgressBar, {
      props: { value: 50, max: 100, variant: 'xp' },
    });

    expect(container.querySelector('.ra-progressbar-xp')).not.toBeNull();
    const fill = container.querySelector('.ra-progressbar-fill')!;
    expect(fill.getAttribute('style')).toContain(
      'background-color: var(--ra-grimm-sparse-bright)',
    );
  });
});

describe('LienAmount', () => {
  it('renders formatLien output for the amount', () => {
    const { getByText } = render(LienAmount, { props: { amount: 1250 } });

    expect(getByText('1,250 Ⱡ')).not.toBeNull();
  });

  it('defaults to md sizing in the mono font', () => {
    const { getByText } = render(LienAmount, { props: { amount: 1250 } });

    const node = getByText('1,250 Ⱡ');
    expect(node.className).toContain('font-mono');
    expect(node.className).toContain('ra-lien-md');
  });

  it('maps sizes to the pinned type scale', () => {
    const { getByText } = render(LienAmount, {
      props: { amount: 99, size: 'lg' },
    });

    const node = getByText('99 Ⱡ');
    expect(node.className).toContain('ra-lien-lg');
    expect(node.className).toContain('text-base');
  });

  it('colors the currency with the torch token', () => {
    const { getByText } = render(LienAmount, { props: { amount: 1250 } });

    const node = getByText('1,250 Ⱡ');
    expect(node.className).toContain('text-torch');
  });

  it('keeps the full amount by default, however big', () => {
    const { getByText } = render(LienAmount, { props: { amount: 12_400 } });

    const node = getByText('12,400 Ⱡ');
    expect(node.hasAttribute('title')).toBe(false);
    expect(node.hasAttribute('aria-label')).toBe(false);
  });

  it('minifies only when compact is asked for', () => {
    const { getByText } = render(LienAmount, {
      props: { amount: 12_400, compact: true },
    });

    const node = getByText('12.4K Ⱡ');
    expect(node.getAttribute('title')).toBe('12,400 Ⱡ');
    expect(node.getAttribute('aria-label')).toBe('12,400 Ⱡ');
  });
});

describe('StatBlock', () => {
  it('renders label and value nodes', () => {
    const { getByText } = render(StatBlock, {
      props: { label: 'ATK', value: 42 },
    });

    const label = getByText('ATK');
    const value = getByText('42');

    expect(label).not.toBeNull();
    expect(value).not.toBeNull();
  });

  it('styles the label in ink-lo uppercase display font', () => {
    const { container } = render(StatBlock, {
      props: { label: 'HP', value: '99/100' },
    });

    const label = container.querySelector('.ra-statblock-label')!;
    expect(label.textContent).toBe('HP');
    expect(label.className).toContain('text-ink-lo');
    expect(label.className).toContain('uppercase');
    expect(label.className).toContain('font-display');
  });

  it('styles the value in mono', () => {
    const { container } = render(StatBlock, {
      props: { label: 'HP', value: '99/100' },
    });

    const value = container.querySelector('.ra-statblock-value')!;
    expect(value.textContent).toBe('99/100');
    expect(value.className).toContain('font-mono');
    expect(value.className).toContain('tabular-nums');
  });

  it('renders the icon node when provided', () => {
    const { container } = render(StatBlock, {
      props: { label: 'LV', value: 42, icon: '⚔️' },
    });

    const icon = container.querySelector('.ra-statblock-icon');
    expect(icon).not.toBeNull();
    expect(icon!.textContent).toBe('⚔️');
  });

  it('omits the icon node when none is provided', () => {
    const { container } = render(StatBlock, {
      props: { label: 'LV', value: 42 },
    });

    expect(container.querySelector('.ra-statblock-icon')).toBeNull();
  });
});
