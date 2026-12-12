import { describe, expect, it } from 'vitest';

import {
  CHAR_TIERS,
  EASE_OUT,
  EASE_SPRING,
  GRIMM_TIERS,
  formatLien,
  tierLabelToken,
  tierName,
  tierToken,
} from '../src/lib';

const tokenCases: ReadonlyArray<[number, string]> = [
  [0, '--ra-rarity-common'],
  [1, '--ra-rarity-uncommon'],
  [2, '--ra-rarity-rare'],
  [3, '--ra-rarity-very-rare'],
  [4, '--ra-rarity-legendary'],
  [5, '--ra-rarity-collector'],
];

const grimmTokenCases: ReadonlyArray<[number, string]> = [
  [0, '--ra-grimm-normal'],
  [1, '--ra-grimm-abnormal'],
  [2, '--ra-grimm-sparse'],
  [3, '--ra-grimm-freaky'],
  [4, '--ra-grimm-mysterious'],
  [5, '--ra-grimm-bloody'],
];

const charNameCases: ReadonlyArray<[number, string]> = [
  [0, 'Common'],
  [1, 'Uncommon'],
  [2, 'Rare'],
  [3, 'Very Rare'],
  [4, 'Legendary'],
  [5, 'Collector'],
];

const grimmNameCases: ReadonlyArray<[number, string]> = [
  [0, 'Normal'],
  [1, 'Abnormal'],
  [2, 'Sparse'],
  [3, 'Freaky'],
  [4, 'Mysterious'],
  [5, 'Bloody'],
];

describe('tier tuples', () => {
  it('exposes the six character tiers in game order', () => {
    expect(CHAR_TIERS).toEqual([
      'common',
      'uncommon',
      'rare',
      'very-rare',
      'legendary',
      'collector',
    ]);
  });

  it('exposes the six Grimm tiers in game order', () => {
    expect(GRIMM_TIERS).toEqual([
      'normal',
      'abnormal',
      'sparse',
      'freaky',
      'mysterious',
      'bloody',
    ]);
  });
});

describe('tierName', () => {
  it.each(charNameCases)('maps character tier %i to %s', (rarity, expected) => {
    expect(tierName(rarity)).toBe(expected);
  });

  it.each(grimmNameCases)('maps Grimm tier %i to %s', (rarity, expected) => {
    expect(tierName(rarity, true)).toBe(expected);
  });

  it('falls back to index 0 for out-of-range values', () => {
    expect(tierName(9)).toBe('Common');
    expect(tierName(-1, true)).toBe('Normal');
  });
});

describe('tierToken', () => {
  it.each(tokenCases)('maps character tier %i to %s', (rarity, expected) => {
    expect(tierToken(rarity)).toBe(expected);
  });

  it.each(grimmTokenCases)('maps Grimm tier %i to %s', (rarity, expected) => {
    expect(tierToken(rarity, true)).toBe(expected);
  });

  it('clamps out-of-range, negative and undefined rarities to index 0', () => {
    expect(tierToken(9)).toBe('--ra-rarity-common');
    expect(tierToken(-1)).toBe('--ra-rarity-common');
    expect(tierToken(undefined as unknown as number)).toBe('--ra-rarity-common');
  });

  it('clamps out-of-range Grimm rarities to index 0', () => {
    expect(tierToken(9, true)).toBe('--ra-grimm-normal');
    expect(tierToken(-1, true)).toBe('--ra-grimm-normal');
  });
});

describe('tierLabelToken', () => {
  const charLabelCases: ReadonlyArray<[number, string]> = [
    [0, '--ra-rarity-common-bright'],
    [1, '--ra-rarity-uncommon-bright'],
    [2, '--ra-rarity-rare-bright'],
    [3, '--ra-rarity-very-rare-bright'],
    [4, '--ra-rarity-legendary-bright'],
    [5, '--ra-rarity-collector-bright'],
  ];

  const grimmLabelCases: ReadonlyArray<[number, string]> = [
    [0, '--ra-grimm-normal-bright'],
    [1, '--ra-grimm-abnormal-bright'],
    [2, '--ra-grimm-sparse-bright'],
    [3, '--ra-grimm-freaky-bright'],
    [4, '--ra-grimm-mysterious-bright'],
    [5, '--ra-ink-hi'],
  ];

  it.each(charLabelCases)('lights character tier %i label with %s', (rarity, expected) => {
    expect(tierLabelToken(rarity)).toBe(expected);
  });

  it.each(grimmLabelCases)('lights Grimm tier %i label with %s', (rarity, expected) => {
    expect(tierLabelToken(rarity, true)).toBe(expected);
  });

  it('falls back to high ink when the tier ramp cannot carry text', () => {
    expect(tierLabelToken(5, true)).toBe('--ra-ink-hi');
  });

  it('clamps out-of-range values', () => {
    expect(tierLabelToken(9)).toBe('--ra-rarity-common-bright');
    expect(tierLabelToken(-1, true)).toBe('--ra-grimm-normal-bright');
  });
});

describe('formatLien', () => {
  it.each([
    [1234, '1,234 Ⱡ'],
    [0, '0 Ⱡ'],
    [-50, '-50 Ⱡ'],
    [1234.9, '1,235 Ⱡ'],
  ] as ReadonlyArray<[number, string]>)('formats %d as %s', (n, expected) => {
    expect(formatLien(n)).toBe(expected);
  });
});

describe('motion easings', () => {
  it('exposes the GSAP easing strings', () => {
    expect(EASE_OUT).toBe('power2.out');
    expect(EASE_SPRING).toBe('back.out(1.4)');
  });
});
