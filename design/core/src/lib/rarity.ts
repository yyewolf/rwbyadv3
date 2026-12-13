export const CHAR_TIERS = [
  'common',
  'uncommon',
  'rare',
  'very-rare',
  'legendary',
  'collector',
] as const;

export const GRIMM_TIERS = [
  'normal',
  'abnormal',
  'sparse',
  'freaky',
  'mysterious',
  'bloody',
] as const;

export type CharTier = (typeof CHAR_TIERS)[number];
export type GrimmTier = (typeof GRIMM_TIERS)[number];

const CHAR_NAMES = [
  'Common',
  'Uncommon',
  'Rare',
  'Very Rare',
  'Legendary',
  'Collector',
] as const;

const GRIMM_NAMES = [
  'Normal',
  'Abnormal',
  'Sparse',
  'Freaky',
  'Mysterious',
  'Bloody',
] as const;

const TIER_COUNT = CHAR_TIERS.length;

function tierIndex(rarity: number): number {
  return Number.isInteger(rarity) && rarity >= 0 && rarity < TIER_COUNT
    ? rarity
    : 0;
}

export function tierName(rarity: number, grimm = false): string {
  const index = tierIndex(rarity);
  return grimm ? GRIMM_NAMES[index] : CHAR_NAMES[index];
}

export function tierToken(rarity: number, grimm = false): string {
  const index = tierIndex(rarity);
  return grimm
    ? `--ra-grimm-${GRIMM_TIERS[index]}`
    : `--ra-rarity-${CHAR_TIERS[index]}`;
}

export function tierLabelToken(rarity: number, grimm = false): string {
  if (grimm && tierIndex(rarity) === GRIMM_TIERS.indexOf('bloody')) {
    return '--ra-ink-hi';
  }
  return `${tierToken(rarity, grimm)}-bright`;
}
