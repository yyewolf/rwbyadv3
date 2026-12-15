// Input for the arena: WASD/ZQSD or the arrows to move, the mouse to aim,
// 1–4 and the mouse buttons for skills, Space to roll, R/E for the
// semblance. On a phone, the left thumb drags a joystick and the buttons
// aim at the boss; a touch on the right of the screen that misses every
// button is the basic attack. Holding an attack keeps attacking.

export type JoyState = { id: number | null; ox: number; oy: number; x: number; y: number };

export type InputActions = {
	/** The socket is open: actions do something. */
	connected(): boolean;
	/** Where the player aims: the mouse, or the boss on a touch screen. */
	aimDir(): [number, number];
	roll(): void;
	semblance(): void;
	useSkill(i: number, aim: [number, number]): void;
};

type Handler = [EventTarget, string, EventListener, AddEventListenerOptions?];

export class InputController {
	readonly keys = new Set<string>();
	readonly mouse = { x: 0, y: 0, inside: false };
	touchMode = false;
	readonly joy: JoyState = { id: null, ox: 0, oy: 0, x: 0, y: 0 };

	private handlers: Handler[] = [];
	/** The touch holding the basic attack down, or -1 for the mouse. */
	private fireId: number | null = null;
	private fireTimer: ReturnType<typeof setInterval> | undefined;

	constructor(
		private view: HTMLCanvasElement,
		private actions: InputActions
	) {
		this.listen(window, 'keydown', (e) => this.keyDown(e as KeyboardEvent));
		this.listen(window, 'keyup', (e) => this.keys.delete((e as KeyboardEvent).key.toLowerCase()));
		this.listen(window, 'blur', () => this.keys.clear());
		this.listen(view, 'mousemove', (e) => {
			const me = e as MouseEvent;
			this.mouse.x = me.clientX;
			this.mouse.y = me.clientY;
			this.mouse.inside = true;
			this.touchMode = false;
		});
		this.listen(view, 'mousedown', (e) => {
			if (!this.actions.connected()) return;
			this.startFire(-1, (e as MouseEvent).button === 2 ? 1 : 0);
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

	private keyDown(e: KeyboardEvent): void {
		const k = e.key.toLowerCase();
		this.keys.add(k);
		if (e.target instanceof HTMLElement && e.target.tagName === 'INPUT') return;
		if (!this.actions.connected()) return;
		if (k === ' ') {
			this.actions.roll();
			e.preventDefault();
		}
		if (k === 'r' || k === 'e') this.actions.semblance();
		if ('1234'.includes(k) && k.length === 1) this.actions.useSkill(+k - 1, this.actions.aimDir());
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
