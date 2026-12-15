/** Offsets of the secondary buttons around the attack button on a touch
 * screen: a quarter circle from straight left to straight up, so the
 * right thumb resting on the attack only slides to reach them. The radius
 * grows with the count so neighbours never overlap. */
export function arc(n: number, small: number): { r: number; at: [number, number][] } {
	if (n <= 0) return { r: 0, at: [] };
	const step = n > 1 ? Math.PI / 2 / (n - 1) : 0;
	const r = Math.round(Math.min(170, Math.max(96, n > 1 ? (small + 6) / step : 0)));
	const at: [number, number][] = [];
	for (let k = 0; k < n; k++) {
		const a = n > 1 ? Math.PI - k * step : (Math.PI * 3) / 4;
		// x: towards the right (negative is left); y: upwards
		at.push([Math.round(r * Math.cos(a)), Math.round(r * Math.sin(a))]);
	}
	return { r, at };
}
