/**
 * Token colors as plain values, for canvas drawing where CSS variables can't
 * reach. Mirrors css/tokens.css; tests/palette.test.ts fails if they drift.
 * In CSS, use the --ra-* variables instead.
 */
const base = {
  canvas0: "#120A1C",
  canvas1: "#1B1029",
  canvas2: "#241539",
  canvas3: "#2E1C49",
  canvas4: "#392258",
  canvas5: "#4A2E73",
  canvas6: "#5D3B92",

  inkHi: "#F2ECFA",
  ink: "#CFC3E0",
  inkLo: "#9C8FB5",
  inkFaint: "#6E6288",

  torchDim: "#A86F1D",
  torch: "#F2A93B",
  torchBright: "#FFC55C",

  teamRed: "#E3374A",
  teamWhite: "#F5F3F7",
  teamBlack: "#121016",
  teamYellow: "#F5C542",

  danger: "#E3374A",
  success: "#7CFC00",

  dustDim: "#3FA7B8",
  dust: "#7FE3F0",
  dustBright: "#C8F7FF",
} as const;

function channels(hex: string): [number, number, number] {
  const h = hex.replace("#", "");
  const full =
    h.length === 3 ? [...h].map((c) => c + c).join("") : h.slice(0, 6);
  const n = parseInt(full, 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

/** Blend two hex colors in sRGB: t=0 gives a, t=1 gives b. Matches CSS `color-mix(in srgb, b t*100%, a)`. */
export function mix(a: string, b: string, t: number): string {
  const ca = channels(a);
  const cb = channels(b);
  return (
    "#" +
    ca
      .map((v, i) =>
        Math.round(v + (cb[i] - v) * t)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
      .toUpperCase()
  );
}

/** A hex color at the given opacity, as a CSS color string a canvas accepts. */
export function alpha(hex: string, a: number): string {
  const [r, g, b] = channels(hex);
  return `rgb(${r} ${g} ${b} / ${a})`;
}

export const palette = {
  ...base,
  /** --ra-danger-dim / --ra-danger-bright: the danger tone shaded toward black or white. */
  dangerDim: mix(base.teamRed, base.teamBlack, 0.4),
  dangerBright: mix(base.teamRed, base.teamWhite, 0.4),
} as const;

export type PaletteColor = keyof typeof palette;
