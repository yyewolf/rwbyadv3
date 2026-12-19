import { describe, expect, it } from 'vitest';

import { formatLien, formatLienCompact } from '../src/lib/lien.js';

describe('formatLienCompact', () => {
  it('keeps amounts under 10,000 in full', () => {
    expect(formatLienCompact(0)).toBe('0 Ⱡ');
    expect(formatLienCompact(999)).toBe('999 Ⱡ');
    expect(formatLienCompact(1234)).toBe('1,234 Ⱡ');
    expect(formatLienCompact(9999)).toBe('9,999 Ⱡ');
  });

  it('minifies 10,000 and above to 3 significant figures', () => {
    expect(formatLienCompact(10_000)).toBe('10.0K Ⱡ');
    expect(formatLienCompact(10_400)).toBe('10.4K Ⱡ');
    expect(formatLienCompact(123_456)).toBe('123K Ⱡ');
    expect(formatLienCompact(999_000)).toBe('999K Ⱡ');
  });

  it('rolls over suffixes at each thousand', () => {
    expect(formatLienCompact(999_999)).toBe('1.00M Ⱡ');
    expect(formatLienCompact(2_345_678)).toBe('2.35M Ⱡ');
    expect(formatLienCompact(1_234_567_890)).toBe('1.23B Ⱡ');
    expect(formatLienCompact(4_567_000_000_000)).toBe('4.57T Ⱡ');
  });

  it('minifies negative amounts with the sign kept', () => {
    expect(formatLienCompact(-12_400)).toBe('-12.4K Ⱡ');
  });

  it('matches formatLien for small amounts', () => {
    for (const n of [0, 7, 999, 4321]) {
      expect(formatLienCompact(n)).toBe(formatLien(n));
    }
  });
});
