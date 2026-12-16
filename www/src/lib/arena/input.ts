// Input for the arena and the dungeon: WASD/ZQSD or the arrows to move,
// 1–4 or J K L I (the right hand's keys) and the mouse buttons for skills,
// Space to roll, R/E/U for the semblance, Tab to switch target. On a phone,
// the left thumb drags a joystick and a touch on the right of the screen
// that misses every button is the basic attack. Holding an attack keeps
// attacking.
//
// Aim follows the last thing the player used: the mouse aims once it moves
// or clicks; the right-hand keys, Tab or a touch hand aim back to the game,
// which picks the target. Nobody needs a mouse to play.

export type JoyState = { id: number | null; ox: number; oy: number; x: number; y: number };

export type InputActions = {
	/** The socket is open: actions do something. */
	connected(): boolean;
	/** Where the player aims: the mouse, or the target when aim is automatic. */
	aimDir(): [number, number];
	roll(): void;
	semblance(): void;
	useSkill(i: number, aim: [number, number]): void;
	/** Tab: the next target, where there are several. */
	cycleTarget?(): void;
};

/** The right hand's skill keys, by skill index: J K L I. */
export const SKILL_KEYS = ['j', 'k', 'l', 'i'];

/** How far the mouse moves, in CSS px, before it takes the aim back. */
const MOUSE_WAKE = 24;

type Handler = [EventTarget, string, EventListener, AddEventListenerOptions?];

export class InputController {
	readonly keys = new Set<string>();
	readonly mouse = { x: 0, y: 0, inside: false };
	touchMode = false;
	/** The mouse aims; otherwise the game picks the target. */
	private mouseAim = false;
	private mouseTravel = 0;
	readonly joy: JoyState = { id: null, ox: 0, oy: 0, x: 0, y: 0 };

	private handlers: Handler[] = [];
	/** The touch holding an attack down, -1 for the mouse, -2 - key for a key. */
	private fireId: number | null = null;
	private fireTimer: ReturnType<typeof setInterval> | undefined;

	constructor(
		private view: HTMLCanvasElement,
		private actions: InputActions
	) {
		this.listen(window, 'keydown', (e) => this.keyDown(e as KeyboardEvent));
		this.listen(window, 'keyup', (e) => this.keyUp(e as KeyboardEvent));
		this.listen(window, 'blur', () => {
			this.keys.clear();
			if (this.fireId !== null && this.fireId <= -2) this.stopFire();
		});
		this.listen(view, 'mousemove', (e) => {
			const me = e as MouseEvent;
			if (this.mouse.inside) {
				this.mouseTravel += Math.hypot(me.clientX - this.mouse.x, me.clientY - this.mouse.y);
			}
			this.mouse.x = me.clientX;
			this.mouse.y = me.clientY;
			this.mouse.inside = true;
			this.touchMode = false;
			// a nudge of the desk does not steal the aim from the keyboard
			if (this.mouseTravel > MOUSE_WAKE) this.mouseAim = true;
		});
		this.listen(view, 'mouseleave', () => {
			this.mouse.inside = false;
		});
		this.listen(view, 'mousedown', (e) => {
			const me = e as MouseEvent;
			this.mouse.x = me.clientX;
			this.mouse.y = me.clientY;
			this.mouse.inside = true;
			this.touchMode = false;
			this.mouseAim = true;
			if (!this.actions.connected()) return;
			this.startFire(-1, me.button === 2 ? 1 : 0);
		});
		this.listen(window, 'mouseup', () => {
			if (this.fireId === -1) this.stopFire();
		});
		this.listen(view, 'contextmenu', (e) => e.preventDefault());
		this.listen(view, 'touchstart', (e) => this.touchStart(e as TouchEvent), { passive: false });
		this.listen(view, 'touchmove', (e) => this.touchMove(e as TouchEvent), { passive: false });
		this.listen(view, 'touchend', (e) => this.touchEnd(e as TouchEvent));
		this.listen(view, 'touchcancel', (e) => this.touchEnd(e as TouchEvent));
	}

	/** The game picks the target: no mouse is aiming. */
	get autoAim(): boolean {
		return this.touchMode || !this.mouseAim || !this.mouse.inside;
	}

	destroy(): void {
		this.stopFire();
		for (const [t, type, fn, opts] of this.handlers) t.removeEventListener(type, fn, opts);
		this.handlers = [];
	}

	/** The current move direction, normalised to length ≤ 1. */
	moveDir(): [number, number] {
		let x = 0;
		let y = 0;
		if (this.keys.has('w') || this.keys.has('z') || this.keys.has('arrowup')) y -= 1;
		if (this.keys.has('s') || this.keys.has('arrowdown')) y += 1;
		if (this.keys.has('a') || this.keys.has('q') || this.keys.has('arrowleft')) x -= 1;
		if (this.keys.has('d') || this.keys.has('arrowright')) x += 1;
		if (this.joy.id !== null) {
			const dx = this.joy.x - this.joy.ox;
			const dy = this.joy.y - this.joy.oy;
			const l = Math.hypot(dx, dy);
			if (l > 8) {
				x = dx / Math.max(l, 45);
				y = dy / Math.max(l, 45);
			}
		}
		const l = Math.hypot(x, y);
		return l > 1 ? [x / l, y / l] : [x, y];
	}

	private listen(
		t: EventTarget,
		type: string,
		fn: EventListener,
		opts?: AddEventListenerOptions
	): void {
		t.addEventListener(type, fn, opts);
		this.handlers.push([t, type, fn, opts]);
	}

	/** The keyboard takes the aim back: the game picks the target again. */
	private keyboardAim(): void {
		this.mouseAim = false;
		this.mouseTravel = 0;
	}

	private keyDown(e: KeyboardEvent): void {
		const k = e.key.toLowerCase();
		this.keys.add(k);
		if (e.target instanceof HTMLElement && e.target.tagName === 'INPUT') return;
		if (k === 'tab') {
			// Tab would walk the focus through the HUD's buttons
			e.preventDefault();
			this.keyboardAim();
			if (this.actions.connected()) this.actions.cycleTarget?.();
			return;
		}
		if (k === ' ') e.preventDefault();
		if (e.repeat || !this.actions.connected()) return;
		if (k === ' ') this.actions.roll();
		if (k === 'r' || k === 'e' || k === 'u') this.actions.semblance();
		const right = SKILL_KEYS.indexOf(k);
		if (right >= 0) {
			this.keyboardAim();
			this.startFire(-2 - right, right);
		} else if ('1234'.includes(k) && k.length === 1) {
			this.startFire(-2 - (+k - 1), +k - 1);
		}
	}

	private keyUp(e: KeyboardEvent): void {
		const k = e.key.toLowerCase();
		this.keys.delete(k);
		let i = SKILL_KEYS.indexOf(k);
		if (i < 0 && '1234'.includes(k) && k.length === 1) i = +k - 1;
		if (i >= 0 && this.fireId === -2 - i) this.stopFire();
	}

	/** Use the skill now and again every frame or so while it is held: the
	 * game drops the tries made during the cooldown. */
	private startFire(id: number, skill: number): void {
		this.stopFire();
		this.fireId = id;
		const fire = () => {
			if (this.actions.connected()) this.actions.useSkill(skill, this.actions.aimDir());
		};
		fire();
		this.fireTimer = setInterval(fire, 50);
	}

	private stopFire(): void {
		clearInterval(this.fireTimer);
		this.fireTimer = undefined;
		this.fireId = null;
	}

	private touchStart(e: TouchEvent): void {
		this.touchMode = true;
		for (const t of Array.from(e.changedTouches)) {
			if (t.clientX < window.innerWidth * 0.55) {
				if (this.joy.id === null) {
					this.joy.id = t.identifier;
					this.joy.ox = this.joy.x = t.clientX;
					this.joy.oy = this.joy.y = t.clientY;
				}
			} else if (this.fireId === null) {
				this.startFire(t.identifier, 0);
			}
		}
		e.preventDefault();
	}

	private touchMove(e: TouchEvent): void {
		for (const t of Array.from(e.changedTouches)) {
			if (t.identifier === this.joy.id) {
				this.joy.x = t.clientX;
				this.joy.y = t.clientY;
			}
		}
		e.preventDefault();
	}

	private touchEnd(e: TouchEvent): void {
		for (const t of Array.from(e.changedTouches)) {
			if (t.identifier === this.joy.id) this.joy.id = null;
			if (t.identifier === this.fireId) this.stopFire();
		}
	}
}
