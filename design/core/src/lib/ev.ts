/** A trained EV amount, always shown with exactly two decimals ("6.43"). */
export function formatEv(ev: number): string {
  return ev.toFixed(2);
}
