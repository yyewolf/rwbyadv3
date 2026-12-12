const LIEN = 'Ⱡ';

const lienFormatter = new Intl.NumberFormat('en-US', {
  maximumFractionDigits: 0,
  minimumFractionDigits: 0,
});

export function formatLien(n: number): string {
  return `${lienFormatter.format(n)} ${LIEN}`;
}
