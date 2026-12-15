/**
 * The font stacks as plain strings, for canvas text where CSS variables can't
 * reach (`ctx.font = \`700 12px ${fonts.display}\``). Mirrors the --ra-font-*
 * tokens; tests/palette.test.ts fails if they drift.
 */
export const fonts = {
  display: "'Chakra Petch', system-ui, sans-serif",
  body: "'Sora', system-ui, sans-serif",
  mono: "'JetBrains Mono', ui-monospace, monospace",
} as const;

/**
 * Starts loading the faces canvas text uses. A browser fetches a web font
 * only once the page uses it, and canvas text alone may not count, so a
 * canvas would draw in the fallback face. Call it when a canvas screen mounts;
 * the next frame after it settles draws in the real face.
 */
export function loadCanvasFonts(): Promise<unknown> {
  if (typeof document === 'undefined' || !document.fonts) return Promise.resolve();
  return Promise.all(
    ['600', '700'].map((w) => document.fonts.load(`${w} 16px ${fonts.display}`)),
  ).catch(() => undefined);
}
