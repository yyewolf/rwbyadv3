// Sound effects for the duel, synthesized with the Web Audio API: the repo has
// no audio assets. Every effect is a few short enveloped oscillators or a
// filtered noise burst, kept soft. The AudioContext is created on the first
// user gesture (browsers block autoplay); until then effects are skipped.

export type Sfx = 'click' | 'reveal' | 'hit' | 'clash' | 'semblance' | 'ko' | 'victory' | 'defeat';

const KEY = 'rwby.duel.muted';
/** Master gain: moderate, well below clipping when effects overlap. */
const VOLUME = 0.35;

let ctx: AudioContext | null = null;
let master: GainNode | null = null;
let muted = readMuted();
const listeners = new Set<(m: boolean) => void>();

function readMuted(): boolean {
	try {
		return localStorage.getItem(KEY) === '1';
	} catch {
		return false;
	}
}

export const isMuted = (): boolean => muted;

export function setMuted(m: boolean): void {
	muted = m;
	try {
		localStorage.setItem(KEY, m ? '1' : '0');
	} catch {
		// Private mode or blocked storage: the choice just lasts for this visit.
	}
	if (master && ctx) master.gain.setTargetAtTime(m ? 0 : VOLUME, ctx.currentTime, 0.02);
	listeners.forEach((fn) => fn(m));
}

export function onMutedChange(fn: (m: boolean) => void): () => void {
	listeners.add(fn);
	return () => listeners.delete(fn);
}

/** Call from a user gesture: creates the context the first time, and wakes it if the browser suspended it. */
export function unlock(): void {
	if (typeof window === 'undefined') return;
	if (!ctx) {
		const AC =
			window.AudioContext ??
			(window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
		if (!AC) return;
		try {
			ctx = new AC();
		} catch {
			return;
		}
		master = ctx.createGain();
		master.gain.value = muted ? 0 : VOLUME;
		master.connect(ctx.destination);
	}
	if (ctx.state === 'suspended') void ctx.resume().catch(() => {});
}

type Tone = {
	type?: OscillatorType;
	from: number;
	to?: number;
	at?: number;
	len: number;
	gain?: number;
};

function tone(t: Tone): void {
	if (!ctx || !master) return;
	const start = ctx.currentTime + (t.at ?? 0);
	const end = start + t.len;
	const o = ctx.createOscillator();
	const g = ctx.createGain();
	o.type = t.type ?? 'sine';
	o.frequency.setValueAtTime(t.from, start);
	if (t.to) o.frequency.exponentialRampToValueAtTime(t.to, end);
	// A short attack and an exponential tail: no clicks, nothing harsh.
	g.gain.setValueAtTime(0.0001, start);
	g.gain.exponentialRampToValueAtTime(t.gain ?? 0.5, start + Math.min(0.012, t.len / 4));
	g.gain.exponentialRampToValueAtTime(0.0001, end);
	o.connect(g).connect(master);
	o.start(start);
	o.stop(end + 0.02);
}

function noise(len: number, freq: number, gain: number, at = 0, to?: number): void {
	if (!ctx || !master) return;
	const start = ctx.currentTime + at;
	const frames = Math.max(1, Math.floor(ctx.sampleRate * len));
	const buf = ctx.createBuffer(1, frames, ctx.sampleRate);
	const data = buf.getChannelData(0);
	for (let i = 0; i < frames; i++) data[i] = Math.random() * 2 - 1;
	const src = ctx.createBufferSource();
	src.buffer = buf;
	const filter = ctx.createBiquadFilter();
	filter.type = 'bandpass';
	filter.Q.value = 0.9;
	filter.frequency.setValueAtTime(freq, start);
	if (to) filter.frequency.exponentialRampToValueAtTime(to, start + len);
	const g = ctx.createGain();
	g.gain.setValueAtTime(gain, start);
	g.gain.exponentialRampToValueAtTime(0.0001, start + len);
	src.connect(filter).connect(g).connect(master);
	src.start(start);
}

const effects: Record<Sfx, () => void> = {
	// Picking a move: a tiny tick.
	click: () => tone({ type: 'triangle', from: 660, to: 520, len: 0.06, gain: 0.35 }),
	// Both picks turned over: a soft rising card flip.
	reveal: () => {
		noise(0.14, 1800, 0.25, 0, 4200);
		tone({ type: 'sine', from: 330, to: 495, len: 0.16, gain: 0.25 });
	},
	// A blow landing: a low thump with a short crack.
	hit: () => {
		tone({ type: 'sine', from: 170, to: 55, len: 0.2, gain: 0.8 });
		noise(0.09, 1400, 0.5, 0, 500);
	},
	// Winning the clash: two bright ascending notes.
	clash: () => {
		tone({ type: 'triangle', from: 523, len: 0.14, gain: 0.4 });
		tone({ type: 'triangle', from: 784, len: 0.22, at: 0.08, gain: 0.4 });
		tone({ type: 'sine', from: 1568, len: 0.3, at: 0.08, gain: 0.12 });
	},
	// A semblance: a shimmering sweep up with a high sparkle.
	semblance: () => {
		tone({ type: 'sine', from: 330, to: 1320, len: 0.45, gain: 0.35 });
		tone({ type: 'triangle', from: 660, to: 1980, len: 0.45, at: 0.05, gain: 0.15 });
		tone({ type: 'sine', from: 2640, len: 0.25, at: 0.3, gain: 0.1 });
		noise(0.4, 3000, 0.12, 0.05, 7000);
	},
	// A fighter going down: a falling tone and a heavy thud.
	ko: () => {
		tone({ type: 'sawtooth', from: 330, to: 70, len: 0.55, gain: 0.22 });
		tone({ type: 'sine', from: 120, to: 40, len: 0.5, at: 0.05, gain: 0.8 });
		noise(0.25, 700, 0.3, 0, 200);
	},
	// Victory: a major arpeggio.
	victory: () => {
		[523.25, 659.25, 783.99, 1046.5].forEach((f, i) => {
			tone({ type: 'triangle', from: f, len: i === 3 ? 0.9 : 0.22, at: i * 0.13, gain: 0.4 });
			tone({ type: 'sine', from: f * 2, len: i === 3 ? 0.9 : 0.22, at: i * 0.13, gain: 0.1 });
		});
	},
	// Defeat: a slow descending minor line.
	defeat: () => {
		[392, 349.23, 293.66, 233.08].forEach((f, i) => {
			tone({ type: 'triangle', from: f, len: i === 3 ? 0.9 : 0.3, at: i * 0.22, gain: 0.35 });
		});
	}
};

export function play(name: Sfx): void {
	if (muted || !ctx || !master || ctx.state !== 'running') return;
	try {
		effects[name]();
	} catch {
		// A sound is never worth breaking the fight for.
	}
}
