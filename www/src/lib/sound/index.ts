// Sound effects for the Activities: recorded, loudness-normalized files from
// the private set at /cdn/sfx/, played with variant picking and voice limits.
// The AudioContext is created on the first user gesture or when a view loads
// its groups (decoding works on a suspended context); until it runs, plays are
// skipped. A missing or broken file is silent: loading and playing never
// throw into a view.

import { IDS, limitsOf, type Group, type SoundId } from './ids';

export type { Group, SoundId } from './ids';

const INDEX_URL = '/cdn/sfx/index.json';
const CDN = '/cdn/sfx/';
const KEY = 'rwby.sound.muted';
const OLD_KEY = 'rwby.duel.muted';
/** Files are loudness-normalized, so the master stays at unity. */
const VOLUME = 1;
/** Jitter around the rendered sound, so no two plays are identical. */
const RATE_JITTER = 0.03;
const DB_JITTER = 1.5;

type SoundEntry = { g: Group; f: string[] };
type SoundIndex = { v: number; sounds: Record<string, SoundEntry> };
type Voice = { src: AudioBufferSourceNode; g: GainNode };

/** Voice limits per id: at most `voices` live at once and `gapMs` between starts. */
export class Limiter {
	private live = new Map<string, number>();
	private started = new Map<string, number>();

	allow(id: string, nowMs: number): boolean {
		const { voices, gapMs } = limitsOf(id);
		const n = this.live.get(id) ?? 0;
		const at = this.started.get(id);
		if (n >= voices) return false;
		if (at !== undefined && nowMs - at < gapMs) return false;
		this.live.set(id, n + 1);
		this.started.set(id, nowMs);
		return true;
	}

	ended(id: string): void {
		this.live.set(id, Math.max(0, (this.live.get(id) ?? 0) - 1));
	}
}

let ctx: AudioContext | null = null;
let master: GainNode | null = null;
let muted = readMuted();
const listeners = new Set<(m: boolean) => void>();

// The index is fetched once per session; a failed fetch may retry on the next load.
let indexPromise: Promise<SoundIndex | null> | null = null;
// Downloaded bytes and decoded buffers, keyed by file and id.
const fileBytes = new Map<string, Promise<ArrayBuffer | null>>();
const decoded = new Map<SoundId, AudioBuffer[]>();
const decodeJobs = new Map<SoundId, Promise<void>>();
const wanted = new Set<Group>();
const lastVariant = new Map<SoundId, number>();
const limiter = new Limiter();
const voices = new Map<SoundId, Voice[]>();
// Loops asked for before they could start (no gesture yet, not decoded yet):
// they start as soon as both are true, unless stopped first.
const pendingLoops = new Map<SoundId, { fadeMs: number; gain: number }>();

function readMuted(): boolean {
	try {
		const cur = localStorage.getItem(KEY);
		if (cur !== null) return cur === '1';
		// First visit with the new key: carry the duel's choice over, once.
		const old = localStorage.getItem(OLD_KEY) === '1';
		localStorage.setItem(KEY, old ? '1' : '0');
		return old;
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

/** Creates the context without waiting for a gesture; decoding needs it, resuming does not. */
function ensureCtx(): boolean {
	if (typeof window === 'undefined' || ctx) return false;
	const AC =
		window.AudioContext ??
		(window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
	if (!AC) return false;
	try {
		ctx = new AC();
	} catch {
		return false;
	}
	master = ctx.createGain();
	master.gain.value = muted ? 0 : VOLUME;
	master.connect(ctx.destination);
	return true;
}

/** Call from a user gesture: creates the context the first time, and wakes it if the browser suspended it. */
export function unlock(): void {
	const fresh = ensureCtx();
	if (ctx && ctx.state === 'suspended')
		void ctx
			.resume()
			.then(flushLoops)
			.catch(() => {});
	// A load before any context could exist decoded nothing; catch up now.
	if (fresh && wanted.size) void loadGroups([...wanted]).catch(() => {});
}

async function fetchIndex(): Promise<SoundIndex | null> {
	if (!indexPromise) {
		indexPromise = (async () => {
			try {
				const res = await fetch(INDEX_URL);
				if (!res.ok) return null;
				const data = (await res.json()) as Partial<SoundIndex>;
				if (!data || data.v !== 1 || typeof data.sounds !== 'object' || !data.sounds) return null;
				const sounds: Record<string, SoundEntry> = {};
				for (const [id, e] of Object.entries(data.sounds)) {
					// Unknown groups and malformed entries are dropped, never trusted.
					if (!e || !IDS.hasOwnProperty(e.g) || !Array.isArray(e.f)) continue;
					sounds[id] = { g: e.g, f: e.f.filter((f) => typeof f === 'string') };
				}
				return { v: 1, sounds };
			} catch {
				return null;
			}
		})();
	}
	return indexPromise;
}

function fetchFile(path: string): Promise<ArrayBuffer | null> {
	let p = fileBytes.get(path);
	if (!p) {
		p = (async () => {
			try {
				const res = await fetch(CDN + path);
				if (!res.ok) return null;
				return await res.arrayBuffer();
			} catch {
				return null;
			}
		})();
		fileBytes.set(path, p);
	}
	return p;
}

async function decode(id: SoundId, paths: string[]): Promise<void> {
	if (!ctx) return;
	const out: AudioBuffer[] = [];
	for (const path of paths) {
		const bytes = await fetchFile(path);
		if (!bytes) continue;
		try {
			// decodeAudioData detaches the buffer; hand it a copy each time.
			out.push(await ctx.decodeAudioData(bytes.slice(0)));
		} catch {
			// A broken file is silent, never an error.
		}
	}
	if (out.length) decoded.set(id, out);
}

async function loadGroups(groups: Group[]): Promise<void> {
	const idx = await fetchIndex();
	if (!idx) {
		// A failed index may come back; the next load tries again.
		indexPromise = null;
		return;
	}
	const jobs: Promise<void>[] = [];
	for (const g of groups) {
		for (const [id, e] of Object.entries(idx.sounds)) {
			const sid = id as SoundId;
			if (e.g !== g || !(IDS[g] as readonly string[]).includes(id)) continue;
			if (decoded.has(sid) || decodeJobs.has(sid)) continue;
			const job = decode(sid, e.f).finally(() => decodeJobs.delete(sid));
			decodeJobs.set(sid, job);
			jobs.push(job);
		}
	}
	if (jobs.length) await Promise.all(jobs);
	flushLoops();
}

function flushLoops(): void {
	for (const [id, o] of [...pendingLoops]) loop(id, o.fadeMs, { gain: o.gain });
}

/** Fetches the index once and decodes the listed groups into the cache. Never rejects. */
export function load(...groups: Group[]): Promise<void> {
	for (const g of groups) wanted.add(g);
	ensureCtx();
	return loadGroups(groups).catch(() => {});
}

/** Picks a variant other than last; with a single variant there is no choice. */
export function pickVariant(n: number, last: number, rand: () => number): number {
	if (n <= 1) return 0;
	const v = Math.floor(rand() * n) % n;
	return v === last ? (v + 1) % n : v;
}

function startVoice(
	id: SoundId,
	buf: AudioBuffer,
	o: { at: number; rate: number; vol: number; loop?: boolean; fadeIn?: number }
): void {
	if (!ctx || !master) return;
	const src = ctx.createBufferSource();
	src.buffer = buf;
	src.playbackRate.value = o.rate;
	if (o.loop) src.loop = true;
	const g = ctx.createGain();
	// A few milliseconds of ramp keep the file from clicking in.
	g.gain.setValueAtTime(0.0001, o.at);
	g.gain.linearRampToValueAtTime(o.vol, o.at + (o.fadeIn ?? 0.005));
	src.connect(g).connect(master);
	const voice: Voice = { src, g };
	voices.set(id, [...(voices.get(id) ?? []), voice]);
	// Every way a voice stops runs through here: a natural end or a stop()'s
	// src.stop both free its slot in the limiter and the voice list.
	src.onended = () => {
		limiter.ended(id);
		voices.set(
			id,
			(voices.get(id) ?? []).filter((v) => v !== voice)
		);
	};
	src.start(o.at);
}

export function play(id: SoundId, opts?: { delay?: number; gain?: number }): void {
	if (muted || !ctx || !master || ctx.state !== 'running') return;
	const list = decoded.get(id);
	if (!list || list.length === 0) return;
	const at = ctx.currentTime + Math.max(0, opts?.delay ?? 0);
	// Limits count from when the voice starts, so sounds scheduled ahead (a batch's
	// flicks) are spaced by their start times, not by when they were asked for.
	if (!limiter.allow(id, at * 1000)) return;
	const vi = pickVariant(list.length, lastVariant.get(id) ?? -1, Math.random);
	lastVariant.set(id, vi);
	const rate = 1 + (Math.random() * 2 - 1) * RATE_JITTER;
	const db = (Math.random() * 2 - 1) * DB_JITTER;
	startVoice(id, list[vi], {
		at,
		rate,
		vol: Math.pow(10, db / 20) * (opts?.gain ?? 1)
	});
}

/** Starts the id looping, fading in over fadeMs; a second loop of the same id is ignored.
 * Muting doesn't stop a loop (the master gain does), so it's there again on unmute. Asked
 * for before the first gesture or before its group decoded, it starts once both happen. */
export function loop(id: SoundId, fadeMs = 400, opts?: { gain?: number }): void {
	if ((voices.get(id) ?? []).length > 0) return;
	const list = decoded.get(id);
	if (!ctx || !master || ctx.state !== 'running' || !list || list.length === 0) {
		pendingLoops.set(id, { fadeMs, gain: opts?.gain ?? 1 });
		return;
	}
	pendingLoops.delete(id);
	if (!limiter.allow(id, ctx.currentTime * 1000)) return;
	const vi = pickVariant(list.length, lastVariant.get(id) ?? -1, Math.random);
	lastVariant.set(id, vi);
	startVoice(id, list[vi], {
		at: ctx.currentTime,
		rate: 1,
		vol: opts?.gain ?? 1,
		loop: true,
		fadeIn: fadeMs / 1000
	});
}

/** Fades the id's live voices out over fadeMs and stops them. */
export function stop(id: SoundId, fadeMs = 150): void {
	pendingLoops.delete(id);
	if (!ctx) return;
	const t = ctx.currentTime;
	for (const v of voices.get(id) ?? []) {
		v.g.gain.cancelScheduledValues(t);
		v.g.gain.setValueAtTime(v.g.gain.value, t);
		v.g.gain.linearRampToValueAtTime(0.0001, t + fadeMs / 1000);
		try {
			v.src.stop(t + fadeMs / 1000 + 0.02);
		} catch {
			// Already stopped; the onended cleanup still runs.
		}
	}
}

export function stopGroup(g: Group, fadeMs = 150): void {
	for (const id of IDS[g]) stop(id, fadeMs);
}

/** The music bed, played by the dungeon and arena views: the themes master at
 * −26 LUFS against the combat one-shots' −20, and this trim keeps them a bed
 * rather than a concert — present under the ambience, never pushing it. The
 * long eases mean the music is simply there when you notice it. */
const MUSIC_GAIN = 0.6;
const MUSIC_IN_MS = 2500;
const MUSIC_OUT_MS = 2000;

export function music(id: SoundId, on: boolean): void {
	if (on) loop(id, MUSIC_IN_MS, { gain: MUSIC_GAIN });
	else stop(id, MUSIC_OUT_MS);
}
