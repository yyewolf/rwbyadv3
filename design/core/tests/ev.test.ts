import { describe, expect, it } from 'vitest';

import { formatEv } from '../src/lib';

describe('formatEv', () => {
  it.each([
    [6.4, '6.40'],
    [0.05, '0.05'],
    [15, '15.00'],
    [0, '0.00'],
    [14.99, '14.99'],
  ] as ReadonlyArray<[number, string]>)('formats %d as %s', (ev, expected) => {
    expect(formatEv(ev)).toBe(expected);
  });
});
