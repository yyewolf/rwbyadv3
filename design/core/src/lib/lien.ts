const LIEN = 'Ⱡ';

const lienFormatter = new Intl.NumberFormat('en-US', {
  maximumFractionDigits: 0,
  minimumFractionDigits: 0,
});

export function formatLien(n: number): string {
  return `${lienFormatter.format(n)} ${LIEN}`;
}

// Suffix per thousand group: 10^3 K, 10^6 M, … up to 10^18 Qi, the full
// int64 range.
const LIEN_SUFFIXES = ['', 'K', 'M', 'B', 'T', 'Qa', 'Qi'];

const lienCompactFormatter = new Intl.NumberFormat('en-US', {
  maximumSignificantDigits: 3,
  minimumSignificantDigits: 3,
});

// formatLienCompact minifies big amounts to three significant figures so
// wallet-sized numbers stay short: under 10,000 it is formatLien, from
// 10,000 up it is 10.0K, 12.4K, 1.00M and so on.
export function formatLienCompact(n: number): string {
  const abs = Math.abs(n);
  if (!Number.isFinite(n) || abs < 10_000) return formatLien(n);

  // Round before picking the suffix, so 999,999 reads 1.00M, not 1,000K.
  const rounded = Number(n.toPrecision(3));
  const group = Math.floor(Math.log10(Math.abs(rounded)) / 3);
  const scale = 10 ** (group * 3);
  return `${lienCompactFormatter.format(rounded / scale)}${LIEN_SUFFIXES[group] ?? ''} ${LIEN}`;
}
