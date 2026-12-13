'use strict';
// Arena prototype client. The world is drawn at half resolution on a small
// canvas and scaled up with nearest-neighbour for the pixel look; text and
// numbers are drawn on top at full resolution.

const $ = (id) => document.getElementById(id);
const LOW = 2; // world px per low-res pixel
const TAU = Math.PI * 2;

let W = 960, H = 640, WALL = 24, PILLARS = [], PR = 12, SPEED = 160;
let ROLL_CD = 2.5, SEM_FULL = 100;
const ROLL = { dist: 130, time: 0.22 }, DASH = { dist: 150, time: 0.18 };

// ---------------------------------------------------------------- colours
function rgb(h) { h = h.replace('#', ''); return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)); }
function shade(h, k) { const c = rgb(h).map((v) => Math.max(0, Math.min(255, Math.round(v * k)))); return `rgb(${c})`; }

// ---------------------------------------------------------------- sprites
// Character bodies are 12×16 pixel templates. Halves are mirrored for the
// front and back views; the side view faces right and is flipped for left.
// k outline, h hair, H hair shade, s skin, e eye, o outfit, O outfit shade,
// a accent, w weapon.
const HALF_FRONT = [
  '....kk', '..kkhh', '.khhhh', '.khhhh', '.khsss', '.khses', '..ksss', '...kko',
  '..kooo', '.koooo', 'kskooo', '..kooo', '..kaaa', '..kOk.', '..kOk.', '..kkk.',
];
const SIDE = [
  '....kkkk....', '...khhhhkk..', '..khhhhhhhk.', '..khhhhhhhk.', '..khhhssssk.', '..khhhssesk.',
  '...khhsssk..', '....kkook...', '...koooook..', '...kooooosk.', '...koooook..', '...kooook...',
  '...kaaaak...', '....kOOk....', '....kOOk....', '....kkkk....',
];
const SIDE_STRIDE = ['...kOkkOk...', '..kOk..kOk..', '..kk....kk..'];

function frontGrid() {
  return HALF_FRONT.map((r) => (r + [...r].reverse().join('')).split(''));
}

function baseGrid(view) {
  if (view === 'side') return SIDE.map((r) => r.split(''));
  const g = frontGrid();
  if (view === 'up') {
    for (let y = 4; y <= 6; y++) for (let x = 0; x < 12; x++) if ('se'.includes(g[y][x])) g[y][x] = 'h';
  }
  return g;
}

function applyBody(g, body, view, frame) {
  const set = (x, y, c) => { if (y >= 0 && y < 16 && x >= 0 && x < 12) g[y][x] = c; };
  // walking legs
  if (frame === 1 || frame === 3) {
    if (view === 'side') SIDE_STRIDE.forEach((r, i) => (g[13 + i] = r.split('')));
    else {
      const side = frame === 1 ? [7, 8, 9] : [2, 3, 4];
      side.forEach((x) => { if (g[15][x] !== '.') g[15][x] = '.'; if (g[14][x] === 'O') g[14][x] = 'k'; });
    }
  }
  if (body === 'heavy') {
    for (let y = 7; y <= 12; y++) {
      const row = g[y];
      const i = row.findIndex((c) => c !== '.');
      const j = 11 - [...row].reverse().findIndex((c) => c !== '.');
      if (i > 0 && row[i] === 'k') { row[i - 1] = 'k'; row[i] = y < 9 ? 'a' : 'O'; }
      if (j < 11 && row[j] === 'k') { row[j + 1] = 'k'; row[j] = y < 9 ? 'a' : 'O'; }
    }
  } else if (body === 'caster') {
    for (let y = 12; y <= 15; y++) {
      const hw = 2 + (y - 12);
      for (let x = 0; x < 12; x++) g[y][x] = '.';
      for (let x = 6 - hw - 1; x <= 5 + hw + 1; x++) set(x, y, x === 6 - hw - 1 || x === 5 + hw + 1 || y === 15 ? 'k' : y === 14 ? 'a' : 'o');
    }
    if (view === 'up') for (let y = 8; y <= 11; y++) for (let x = 0; x < 12; x++) if (g[y][x] === 'o') g[y][x] = 'a';
  } else if (body === 'light') {
    for (let x = 0; x < 12; x++) if (g[7][x] === 'o') g[7][x] = 'a';
    if (view === 'up') for (let y = 8; y <= 12; y++) for (let x = 0; x < 12; x++) if (g[y][x] === 'o') g[y][x] = 'a';
  } else if (body === 'ranged') {
    if (view === 'side') { set(10, 9, 'w'); set(11, 9, 'w'); set(11, 8, 'w'); }
    else if (view === 'down') { set(10, 11, 'w'); set(10, 12, 'w'); set(11, 12, 'w'); }
    else { set(1, 9, 'w'); set(1, 8, 'w'); }
  }
  if (frame === 4) { // attack: weapon thrust towards the facing
    if (view === 'side') { set(10, 9, 's'); set(11, 9, 'w'); set(11, 8, 'w'); set(11, 7, 'w'); }
    else if (view === 'down') { set(10, 11, 'w'); set(10, 12, 'w'); set(10, 13, 'w'); set(11, 14, 'w'); }
    else { set(10, 7, 'w'); set(10, 6, 'w'); set(11, 5, 'w'); }
  }
  return g;
}

const spriteCache = new Map();
function charSprite(body, pal, view, frame) {
  const key = `${body}|${pal}|${view}|${frame}`;
  let c = spriteCache.get(key);
  if (c) return c;
  const colours = {
    k: '#140f1c', h: pal[0], H: shade(pal[0], 0.7), s: pal[3] || '#f0d2bd', e: '#1a1424',
    o: pal[1], O: shade(pal[1], 0.65), a: pal[2], w: '#c9d0dc',
  };
  const g = applyBody(baseGrid(view), body, view, frame);
  c = document.createElement('canvas');
  c.width = 12; c.height = 16;
  const x = c.getContext('2d');
  g.forEach((row, yy) => row.forEach((ch, xx) => {
    if (ch === '.') return;
    x.fillStyle = colours[ch] || '#f0f';
    x.fillRect(xx, yy, 1, 1);
  }));
  spriteCache.set(key, c);
  return c;
}

// Grimm are drawn procedurally on a small canvas, rotated towards their
// facing, then stamped onto the low-res world.
const grimmCanvas = document.createElement('canvas');
function drawGrimm(b, t, moving) {
  const size = b.body === 'giant' ? 72 : 56;
  grimmCanvas.width = grimmCanvas.height = size;
  const c = grimmCanvas.getContext('2d');
  c.imageSmoothingEnabled = false;
  c.translate(size / 2, size / 2);
  c.rotate(Math.atan2(b.fy, b.fx) + Math.PI / 2);
  const BLACK = '#100b12', FUR = '#2a1d2c', BONE = '#ece4d8', RED = '#ff2a3a';
  const accent = b.rage ? '#ff7a1a' : RED;
  const stride = moving ? Math.sin(t * 12) * 3 : 0;
  const ell = (x, y, rx, ry, col) => { c.fillStyle = col; c.beginPath(); c.ellipse(x, y, rx, ry, 0, 0, TAU); c.fill(); };
  const tri = (pts, col) => { c.fillStyle = col; c.beginPath(); c.moveTo(pts[0], pts[1]); for (let i = 2; i < pts.length; i += 2) c.lineTo(pts[i], pts[i + 1]); c.fill(); };

  if (b.body === 'beast') {
    ell(-10, -6 + stride, 3, 5, BLACK); ell(10, -6 - stride, 3, 5, BLACK);
    ell(-9, 9 - stride, 3, 5, BLACK); ell(9, 9 + stride, 3, 5, BLACK);
    tri([-3, 16, 3, 16, 0, 24 + stride], BLACK);
    ell(0, 2, 10, 15, BLACK); ell(0, 3, 7, 11, FUR);
    for (const y of [-2, 4, 10]) tri([-2, y + 2, 2, y + 2, 0, y - 3], BONE);
    ell(0, -15, 7, 7, BLACK);
    tri([-6, -14, 6, -14, 0, -23], BONE);
    tri([-6, -16, -9, -22, -3, -18], BONE); tri([6, -16, 9, -22, 3, -18], BONE);
    c.fillStyle = accent; c.fillRect(-4, -18, 2, 1); c.fillRect(2, -18, 2, 1); c.fillRect(-1, -21, 2, 2);
  } else if (b.body === 'flyer') {
    const flap = Math.sin(t * (moving ? 9 : 5)) * 6;
    tri([-6, -4, -26 - flap, -2, -22 - flap, 10, -6, 8], BLACK);
    tri([6, -4, 26 + flap, -2, 22 + flap, 10, 6, 8], BLACK);
    tri([-8, 0, -20 - flap, 4, -8, 6], FUR); tri([8, 0, 20 + flap, 4, 8, 6], FUR);
    tri([-5, 12, 5, 12, 0, 24], BLACK);
    ell(0, 2, 7, 12, BLACK); ell(0, 3, 4, 8, FUR);
    ell(0, -12, 5, 6, BLACK);
    tri([-4, -13, 4, -13, 0, -22], BONE);
    c.fillStyle = accent; c.fillRect(-3, -14, 2, 1); c.fillRect(1, -14, 2, 1);
  } else { // giant
    const arm = moving ? Math.sin(t * 6) * 4 : Math.sin(t * 2) * 1;
    ell(-22, -8 + arm, 5, 14, BLACK); ell(22, -8 - arm, 5, 14, BLACK);
    tri([-22, -20 + arm, -24, -30 + arm, -19, -22 + arm], BONE); tri([22, -20 - arm, 24, -30 - arm, 19, -22 - arm], BONE);
    for (let i = 0; i < 3; i++) ell(0, 20 + i * 6 + stride * (i % 2), 6 - i, 4, BLACK);
    ell(0, 0, 19, 22, BLACK); ell(0, 2, 14, 17, FUR);
    for (const [x, y] of [[-8, -6], [8, -6], [-10, 6], [10, 6], [0, 12]]) tri([x - 3, y + 2, x + 3, y + 2, x, y - 4], BONE);
    ell(0, -20, 9, 8, BLACK);
    tri([-8, -19, 8, -19, 0, -31], BONE);
    c.fillStyle = accent;
    for (const [x, y] of [[-5, -23], [3, -23], [-2, -26], [-7, -20], [5, -20]]) c.fillRect(x, y, 2, 1);
  }
  if (b.fl) {
    c.globalCompositeOperation = 'source-atop';
    c.fillStyle = 'rgb(255 255 255 / 0.75)';
    c.fillRect(-size, -size, size * 2, size * 2);
  }
  c.setTransform(1, 0, 0, 1, 0, 0);
  return grimmCanvas;
}

// ---------------------------------------------------------------- floor
const floor = document.createElement('canvas');
function buildFloor() {
  floor.width = W / LOW; floor.height = H / LOW;
  const c = floor.getContext('2d');
  let seed = 7;
  const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
  c.fillStyle = '#231b2e'; c.fillRect(0, 0, floor.width, floor.height);
  const T = 16;
  for (let y = 0; y < floor.height; y += T) for (let x = 0; x < floor.width; x += T) {
    const off = (y / T) % 2 ? T / 2 : 0;
    const v = 30 + Math.floor(rnd() * 10);
    c.fillStyle = `rgb(${v + 6},${v - 2},${v + 16})`;
    c.fillRect(x + off - T / 2 + 1, y + 1, T - 2, T - 2);
    c.fillStyle = `rgb(${v + 14},${v + 6},${v + 24})`;
    c.fillRect(x + off - T / 2 + 1, y + 1, T - 2, 1);
    if (rnd() < 0.15) { c.fillStyle = '#1a1322'; c.fillRect(x + off - 4 + rnd() * 8, y + 4 + rnd() * 6, 3 + rnd() * 4, 1); }
  }
  // a faded emblem in the middle
  c.strokeStyle = 'rgb(179 18 46 / 0.18)'; c.lineWidth = 2;
  c.beginPath(); c.arc(floor.width / 2, floor.height / 2, 70, 0, TAU); c.stroke();
  c.beginPath(); c.arc(floor.width / 2, floor.height / 2, 54, 0, TAU); c.stroke();
  // walls
  const w = WALL / LOW;
  c.fillStyle = '#120c19';
  c.fillRect(0, 0, floor.width, w); c.fillRect(0, floor.height - w, floor.width, w);
  c.fillRect(0, 0, w, floor.height); c.fillRect(floor.width - w, 0, w, floor.height);
  c.fillStyle = '#2d2140';
  for (let x = 0; x < floor.width; x += 8) { c.fillRect(x + ((x / 8) % 2) * 4, w - 3, 6, 2); c.fillRect(x, floor.height - w + 1, 6, 1); }
  c.fillStyle = '#3d2d55'; c.fillRect(w, w, floor.width - 2 * w, 1);
}

// ---------------------------------------------------------------- state
const view = $('view');
const ctx = view.getContext('2d');
const low = document.createElement('canvas');
const lctx = low.getContext('2d');

let ws = null, meId = 0, roster = new Map(), snap = null, phase = 'fight';
const ents = new Map(); // id -> display entity
const boss = { x: W / 2, y: H / 2, tx: W / 2, ty: H / 2, fx: 0, fy: 1, r: 30, body: 'beast', moving: false };
const pred = { x: 0, y: 0, ready: false, motion: null };
const history = []; // {sq, x, y}
let seq = 0, lastSend = 0, lastSent = '';
const fx = []; // low-res effects
const texts = []; // full-res floating numbers
let shake = 0, now = performance.now() / 1000, fps = 0;
let mySkills = [];

// ---------------------------------------------------------------- input
const keys = new Set();
const mouse = { x: 0, y: 0, inside: false };
let touchMode = false;
const joy = { id: null, ox: 0, oy: 0, x: 0, y: 0 };

addEventListener('keydown', (e) => {
  if (!ws || e.target.tagName === 'INPUT') return;
  const k = e.key.toLowerCase();
  keys.add(k);
  if (k === ' ') { roll(); e.preventDefault(); }
  if (k === 'r' || k === 'e') semblance();
  if ('1234'.includes(k) && k.length === 1) useSkill(+k - 1, aimDir());
});
addEventListener('keyup', (e) => keys.delete(e.key.toLowerCase()));
addEventListener('blur', () => keys.clear());
view.addEventListener('mousemove', (e) => { mouse.x = e.clientX; mouse.y = e.clientY; mouse.inside = true; touchMode = false; });
view.addEventListener('mousedown', (e) => { if (!ws) return; useSkill(e.button === 2 ? 1 : 0, aimDir()); });
view.addEventListener('contextmenu', (e) => e.preventDefault());

view.addEventListener('touchstart', (e) => {
  touchMode = true;
  for (const t of e.changedTouches) {
    if (joy.id === null && t.clientX < innerWidth * 0.55) { joy.id = t.identifier; joy.ox = joy.x = t.clientX; joy.oy = joy.y = t.clientY; }
  }
  e.preventDefault();
}, { passive: false });
view.addEventListener('touchmove', (e) => {
  for (const t of e.changedTouches) if (t.identifier === joy.id) { joy.x = t.clientX; joy.y = t.clientY; }
  e.preventDefault();
}, { passive: false });
const endTouch = (e) => { for (const t of e.changedTouches) if (t.identifier === joy.id) joy.id = null; };
view.addEventListener('touchend', endTouch);
view.addEventListener('touchcancel', endTouch);

function moveDir() {
  let x = 0, y = 0;
  if (keys.has('w') || keys.has('z') || keys.has('arrowup')) y -= 1;
  if (keys.has('s') || keys.has('arrowdown')) y += 1;
  if (keys.has('a') || keys.has('q') || keys.has('arrowleft')) x -= 1;
  if (keys.has('d') || keys.has('arrowright')) x += 1;
  if (joy.id !== null) {
    const dx = joy.x - joy.ox, dy = joy.y - joy.oy, l = Math.hypot(dx, dy);
    if (l > 8) { x = dx / Math.max(l, 45); y = dy / Math.max(l, 45); }
  }
  const l = Math.hypot(x, y);
  return l > 1 ? [x / l, y / l] : [x, y];
}

function aimDir() {
  if (touchMode || !mouse.inside) return norm(boss.x - pred.x, boss.y - pred.y);
  const [wx, wy] = screenToWorld(mouse.x, mouse.y);
  return norm(wx - pred.x, wy - pred.y);
}
function norm(x, y) { const l = Math.hypot(x, y) || 1; return [x / l, y / l]; }

function send(o) { if (ws && ws.readyState === 1) ws.send(JSON.stringify(o)); }

function myState() { return snap && snap.p.find((p) => p.id === meId); }

function useSkill(i, [ax, ay]) {
  const me = myState(), s = mySkills[i];
  if (!me || !s || me.dn || phase !== 'fight' || (me.cd[i] || 0) > 0.05 || pred.motion) return;
  send({ t: 'sk', i, fx: ax, fy: ay });
  facing = [ax, ay];
  attackAnim = 0.2;
  if (s.kind === 'melee') fx.push({ k: 'slash', x: pred.x, y: pred.y, dx: ax, dy: ay, t: 0, d: 0.16 });
  if (s.kind === 'dash') { pred.motion = { dx: ax, dy: ay, t: 0, ...DASH }; fx.push({ k: 'dust', x: pred.x, y: pred.y, t: 0, d: 0.3 }); }
}
function roll() {
  const me = myState();
  if (!me || me.dn || phase !== 'fight' || me.rcd > 0.05 || pred.motion) return;
  send({ t: 'roll' });
  let [dx, dy] = moveDir();
  if (!dx && !dy) [dx, dy] = facing;
  [dx, dy] = norm(dx, dy);
  pred.motion = { dx, dy, t: 0, ...ROLL };
  fx.push({ k: 'dust', x: pred.x, y: pred.y, t: 0, d: 0.3 });
}
function semblance() {
  const me = myState();
  if (!me || me.dn || me.ch < SEM_FULL || phase !== 'fight') return;
  send({ t: 'sem' });
}

// ---------------------------------------------------------------- physics (client prediction)
function collide(x, y, r) {
  const push = (cx, cy, cr) => {
    let dx = x - cx, dy = y - cy, l = Math.hypot(dx, dy);
    if (l < r + cr) { if (l < 1e-6) { dx = 0; dy = 1; l = 1; } x = cx + (dx * (r + cr)) / l; y = cy + (dy * (r + cr)) / l; }
  };
  for (const p of PILLARS) push(p.p.X, p.p.Y, p.r);
  push(boss.x, boss.y, boss.r);
  x = Math.max(WALL + r, Math.min(W - WALL - r, x));
  y = Math.max(WALL + r, Math.min(H - WALL - r, y));
  return [x, y];
}

let facing = [0, -1], attackAnim = 0;

function predict(dt) {
  const me = myState();
  if (!me) return;
  if (me.dn) { pred.x = me.x; pred.y = me.y; pred.motion = null; return; }
  if (pred.motion) {
    const m = pred.motion;
    [pred.x, pred.y] = collide(pred.x + (m.dx * m.dist / m.time) * dt, pred.y + (m.dy * m.dist / m.time) * dt, PR);
    m.t += dt;
    if (m.t >= m.time) pred.motion = null;
    return;
  }
  const [mx, my] = moveDir();
  if (mx || my) [pred.x, pred.y] = collide(pred.x + mx * SPEED * dt, pred.y + my * SPEED * dt, PR);
}

function sendInput(t) {
  const [mx, my] = moveDir();
  let f = facing;
  if (!touchMode && mouse.inside) f = aimDir();
  else if (mx || my) f = norm(mx, my);
  facing = f;
  const key = `${mx.toFixed(2)},${my.toFixed(2)},${f[0].toFixed(1)},${f[1].toFixed(1)}`;
  if (key === lastSent && t - lastSend < 0.1) return;
  if (t - lastSend < 0.045) return;
  seq++;
  send({ t: 'mv', x: mx, y: my, fx: f[0], fy: f[1], sq: seq });
  history.push({ sq: seq, x: pred.x, y: pred.y });
  if (history.length > 120) history.shift();
  lastSend = t; lastSent = key;
}

// Reconcile: compare the server's position for our last processed input
// with where we were when we sent it, and fold the difference in gently.
function reconcile(me) {
  if (!pred.ready) { pred.x = me.x; pred.y = me.y; pred.ready = true; return; }
  if (me.dn) return;
  const h = history.find((e) => e.sq === me.sq);
  const bx = h ? h.x : pred.x, by = h ? h.y : pred.y;
  const ex = me.x - bx, ey = me.y - by, err = Math.hypot(ex, ey);
  if (err > 90) { pred.x = me.x; pred.y = me.y; history.length = 0; return; }
  const k = me.rl || pred.motion ? 0.1 : 0.3;
  pred.x += ex * k; pred.y += ey * k;
  for (const e of history) { e.x += ex * k; e.y += ey * k; }
  while (history.length && history[0].sq < me.sq) history.shift();
}

// ---------------------------------------------------------------- network
function connect(name, card) {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws';
  ws = new WebSocket(`${proto}://${location.host}/ws?name=${encodeURIComponent(name)}&card=${encodeURIComponent(card)}`);
  ws.onmessage = (e) => onMessage(JSON.parse(e.data));
  ws.onclose = () => { ws = null; $('banner').classList.remove('hidden'); $('banner').innerHTML = '<h2>Disconnected</h2><p>Reload the page to rejoin.</p>'; };
}

function onMessage(m) {
  if (m.t === 'welcome') {
    meId = m.id; W = m.w; H = m.h; WALL = m.wall; PILLARS = m.pillars; PR = m.r; SPEED = m.speed;
    ROLL_CD = m.rollCd; SEM_FULL = m.semFull; mySkills = m.skills;
    setRoster(m.roster);
    buildFloor(); buildSkills(); resize();
    return;
  }
  if (m.t === 'roster') { setRoster(m.roster); return; }
  if (m.t !== 's') return;
  snap = m;
  phase = m.ph;
  const b = m.b;
  boss.tx = b.x; boss.ty = b.y; boss.fx = b.fx; boss.fy = b.fy; boss.r = b.r; boss.body = b.body;
  boss.moving = b.st === 'idle' || b.st === 'charge'; boss.data = b;
  const seen = new Set();
  for (const p of m.p) {
    seen.add(p.id);
    let e = ents.get(p.id);
    if (!e) { e = { x: p.x, y: p.y, walk: 0 }; ents.set(p.id, e); }
    e.tx = p.x; e.ty = p.y; e.s = p;
    if (p.id === meId) reconcile(p);
  }
  for (const id of ents.keys()) if (!seen.has(id)) ents.delete(id);
  for (const ev of m.ev || []) onEvent(ev);
  updateHud();
}

function setRoster(list) {
  roster = new Map(list.map((r) => [r.id, r]));
  const party = $('party');
  party.innerHTML = '';
  for (const r of list) {
    const d = document.createElement('div');
    d.className = 'm' + (r.id === meId ? ' me' : '');
    d.id = 'pm' + r.id;
    d.innerHTML = `<img src="/img/${r.card}/icon" alt=""><div><span class="dl"></span>${esc(r.name)}</div><div class="bar"><i></i></div>`;
    party.appendChild(d);
  }
}
function esc(s) { return s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]); }

function onEvent(ev) {
  const mine = ev.id === meId;
  switch (ev.k) {
    case 'hit':
      texts.push({ x: ev.x, y: ev.y, n: ev.n, col: mine ? '#fff' : '#c9bde0', size: mine ? 22 : 15, t: 0, d: 0.8, vx: (Math.random() - 0.5) * 30 });
      fx.push({ k: 'spark', x: ev.x, y: ev.y + 10, t: 0, d: 0.18 });
      break;
    case 'hurt':
      texts.push({ x: ev.x, y: ev.y, n: ev.n, col: '#ff5a64', size: mine ? 22 : 15, t: 0, d: 0.9, vx: 0 });
      if (mine) shake = 0.25;
      break;
    case 'heal':
      texts.push({ x: ev.x, y: ev.y, n: '+' + ev.n, col: '#59d18a', size: 16, t: 0, d: 0.9, vx: 0 });
      break;
    case 'slash':
      if (!mine) fx.push({ k: 'slash', x: ev.x, y: ev.y, dx: ev.dx, dy: ev.dy, t: 0, d: 0.16 });
      break;
    case 'roll':
      if (!mine) fx.push({ k: 'dust', x: ev.x, y: ev.y, t: 0, d: 0.3 });
      break;
    case 'sem':
      fx.push({ k: 'sem', x: ev.x, y: ev.y, t: 0, d: 0.5 });
      if (mine) shake = 0.2;
      break;
    case 'boom':
      fx.push({ k: 'boom', x: ev.x, y: ev.y, t: 0, d: 0.25 });
      break;
    case 'down':
      fx.push({ k: 'boom', x: ev.x, y: ev.y, t: 0, d: 0.4 });
      break;
  }
}

// ---------------------------------------------------------------- HUD
function buildSkills() {
  const box = $('skills');
  box.innerHTML = '';
  const icon = { melee: 'melee', ranged: 'shot', dash: 'dash' };
  mySkills.forEach((s, i) => {
    const b = document.createElement('button');
    b.className = 'sk'; b.id = 'sk' + i;
    b.innerHTML = `<span class="key">${i === 0 ? '1·LMB' : i + 1}</span><span class="kind">${icon[s.kind]}</span><span class="t"></span>${esc(s.name)}`;
    b.addEventListener('pointerdown', (e) => { e.preventDefault(); useSkill(i, touchMode ? norm(boss.x - pred.x, boss.y - pred.y) : aimDir()); });
    box.appendChild(b);
  });
  const r = document.createElement('button');
  r.className = 'sk'; r.id = 'skroll';
  r.innerHTML = '<span class="key">Space</span><span class="t"></span>Roll';
  r.addEventListener('pointerdown', (e) => { e.preventDefault(); roll(); });
  box.appendChild(r);
  const s = document.createElement('button');
  s.className = 'sk sem'; s.id = 'sksem';
  s.innerHTML = '<span class="key">R</span><span class="t"></span>Semblance';
  s.addEventListener('pointerdown', (e) => { e.preventDefault(); semblance(); });
  box.appendChild(s);
}

const fmtTime = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;

function updateHud() {
  const b = snap.b;
  $('bname').textContent = `${b.name} · Lv 20`;
  $('btime').textContent = fmtTime(snap.tl);
  $('bhp').style.transform = `scaleX(${b.hp / b.mhp})`;
  $('bghost').style.transform = `scaleX(${b.hp / b.mhp})`;
  $('bossbar').classList.toggle('rage', !!b.rage);
  const me = myState();
  if (me) {
    $('hp').style.transform = `scaleX(${me.hp / me.mhp})`;
    $('aura').style.transform = `scaleX(${me.au / me.mau})`;
    $('hpTxt').textContent = `${me.hp} / ${me.mhp}`;
    $('auraTxt').textContent = `${me.au} / ${me.mau}`;
    mySkills.forEach((s, i) => {
      const el = $('sk' + i); if (!el) return;
      const cd = me.cd[i] || 0;
      el.style.setProperty('--cd', cd > 0 ? cd / s.cd : 0);
      el.querySelector('.t').textContent = cd > 0.05 ? cd.toFixed(1) : '';
    });
    const r = $('skroll');
    if (r) { r.style.setProperty('--cd', me.rcd / ROLL_CD); r.querySelector('.t').textContent = me.rcd > 0.05 ? me.rcd.toFixed(1) : ''; }
    const s = $('sksem');
    if (s) { s.style.setProperty('--ch', me.ch / SEM_FULL); s.classList.toggle('ready', me.ch >= SEM_FULL); s.querySelector('.t').textContent = me.ch >= SEM_FULL ? '' : Math.floor(me.ch) + '%'; }
    $('downmsg').classList.toggle('hidden', !me.dn);
    if (me.dn) $('downmsg').textContent = `Knocked out, back in ${Math.ceil(me.dn)}…`;
  }
  for (const p of snap.p) {
    const el = $('pm' + p.id); if (!el) continue;
    el.classList.toggle('down', !!p.dn);
    el.querySelector('.bar i').style.transform = `scaleX(${p.hp / p.mhp})`;
    el.querySelector('.dl').textContent = p.dl;
  }
  const banner = $('banner');
  if (snap.ph === 'fight') banner.classList.add('hidden');
  else {
    banner.classList.remove('hidden');
    const rows = [...snap.p].sort((a, c) => c.dl - a.dl)
      .map((p) => `<tr><td>${esc(roster.get(p.id)?.name || '?')}</td><td>${p.dl}</td></tr>`).join('');
    banner.innerHTML = `<h2>${snap.ph === 'won' ? 'Victory!' : 'The Grimm got away'}</h2><div>${snap.ph === 'won' ? `${esc(b.name)} is down.` : 'Time ran out.'} Next fight soon…</div><table>${rows}</table>`;
  }
}

// ---------------------------------------------------------------- render
// The camera follows you: about 620×400 world px are visible, whatever
// the screen's shape, and it never shows past the arena's edges.
let scale = 1, ox = 0, oy = 0, camX = 0, camY = 0, visW = 0, visH = 0;
const VIEW_AREA = 620 * 400;
function resize() {
  const dpr = devicePixelRatio || 1;
  view.width = Math.floor(innerWidth * dpr); view.height = Math.floor(innerHeight * dpr);
  low.width = W / LOW; low.height = H / LOW;
  scale = Math.sqrt((view.width * view.height) / VIEW_AREA);
  scale = Math.max(scale, view.width / W, view.height / H);
  visW = view.width / scale; visH = view.height / scale;
}
function updateCamera(dt, snapNow) {
  const fx_ = pred.ready ? pred.x : W / 2, fy_ = pred.ready ? pred.y : H / 2;
  const tx = Math.max(0, Math.min(W - visW, fx_ - visW / 2));
  const ty = Math.max(0, Math.min(H - visH, fy_ - visH / 2));
  const k = snapNow ? 1 : Math.min(1, dt * 8);
  camX += (tx - camX) * k; camY += (ty - camY) * k;
  ox = -camX * scale; oy = -camY * scale;
}
addEventListener('resize', resize);

function screenToWorld(cx, cy) {
  const dpr = devicePixelRatio || 1;
  return [(cx * dpr - ox) / scale, (cy * dpr - oy) / scale];
}

function viewOf(fx_, fy_) {
  if (Math.abs(fx_) > Math.abs(fy_)) return { v: 'side', flip: fx_ < 0 };
  return { v: fy_ > 0 ? 'down' : 'up', flip: false };
}

function drawTele(c, t) {
  const p = 1 - Math.max(0, t.t) / t.tt;
  const x = t.x / LOW, y = t.y / LOW, R = t.r / LOW;
  const angle = Math.atan2(t.dy, t.dx);
  const path = (k) => {
    c.beginPath();
    if (t.k === 'circle') c.arc(x, y, R * k, 0, TAU);
    else if (t.k === 'ring') { c.arc(x, y, (t.r / LOW) + ((t.r2 - t.r) / LOW) * k, 0, TAU); c.arc(x, y, t.r / LOW, 0, TAU, true); }
    else if (t.k === 'cone') { c.moveTo(x, y); c.arc(x, y, R * k, angle - t.arc / 2, angle + t.arc / 2); c.closePath(); }
    else if (t.k === 'line') {
      const w = t.w / LOW / 2, L = R * k, nx = -t.dy, ny = t.dx;
      c.moveTo(x + nx * w, y + ny * w); c.lineTo(x + nx * w + t.dx * L, y + ny * w + t.dy * L);
      c.lineTo(x - nx * w + t.dx * L, y - ny * w + t.dy * L); c.lineTo(x - nx * w, y - ny * w); c.closePath();
    }
  };
  const blink = p > 0.75 && Math.floor(now * 16) % 2 === 0;
  path(1);
  c.fillStyle = blink ? 'rgb(255 60 70 / 0.32)' : 'rgb(255 40 60 / 0.16)';
  c.fill('evenodd');
  c.strokeStyle = 'rgb(255 70 80 / 0.85)'; c.lineWidth = 1; c.stroke();
  path(Math.max(0.02, p));
  c.fillStyle = 'rgb(255 40 60 / 0.30)';
  c.fill('evenodd');
}

function drawFx(c, dt) {
  for (let i = fx.length - 1; i >= 0; i--) {
    const f = fx[i];
    f.t += dt;
    const p = f.t / f.d;
    if (p >= 1) { fx.splice(i, 1); continue; }
    const x = f.x / LOW, y = f.y / LOW;
    c.save();
    if (f.k === 'slash') {
      const a = Math.atan2(f.dy, f.dx);
      c.strokeStyle = `rgb(255 255 255 / ${1 - p})`; c.lineWidth = 2;
      c.beginPath(); c.arc(x, y, 18 + p * 6, a - 0.9 + p * 0.6, a + 0.9 + p * 0.6); c.stroke();
    } else if (f.k === 'dust') {
      c.fillStyle = `rgb(200 190 220 / ${0.5 * (1 - p)})`;
      for (let k = 0; k < 4; k++) c.fillRect(x - 4 + k * 3, y + 6 - p * 4 - (k % 2) * 2, 2, 2);
    } else if (f.k === 'spark') {
      c.fillStyle = `rgb(255 240 180 / ${1 - p})`;
      for (let k = 0; k < 5; k++) { const a = k * 1.3; c.fillRect(x + Math.cos(a) * p * 14, y + Math.sin(a) * p * 14, 2, 2); }
    } else if (f.k === 'sem') {
      c.strokeStyle = `rgb(242 193 78 / ${1 - p})`; c.lineWidth = 3;
      c.beginPath(); c.arc(x, y, 10 + p * 60, 0, TAU); c.stroke();
      c.strokeStyle = `rgb(255 255 255 / ${0.6 * (1 - p)})`; c.lineWidth = 1;
      c.beginPath(); c.arc(x, y, 6 + p * 45, 0, TAU); c.stroke();
    } else if (f.k === 'boom') {
      c.fillStyle = `rgb(255 80 60 / ${0.35 * (1 - p)})`;
      c.beginPath(); c.arc(x, y, 8 + p * 20, 0, TAU); c.fill();
    }
    c.restore();
  }
}

const outline = document.createElement('canvas');
function outlined(g, col) {
  outline.width = g.width; outline.height = g.height;
  const o = outline.getContext('2d');
  o.drawImage(g, 0, 0);
  o.globalCompositeOperation = 'source-in';
  o.fillStyle = col; o.fillRect(0, 0, g.width, g.height);
  return outline;
}

function render(dt) {
  updateCamera(dt, !pred.ready);
  const c = lctx;
  c.imageSmoothingEnabled = false;
  c.drawImage(floor, 0, 0);

  // pillars
  for (const p of PILLARS) {
    const x = p.p.X / LOW, y = p.p.Y / LOW, r = p.r / LOW;
    c.fillStyle = 'rgb(0 0 0 / 0.35)'; c.beginPath(); c.ellipse(x + 2, y + 3, r, r * 0.8, 0, 0, TAU); c.fill();
    c.fillStyle = '#3a2c4e'; c.beginPath(); c.arc(x, y, r, 0, TAU); c.fill();
    c.fillStyle = '#54406e'; c.beginPath(); c.arc(x - 2, y - 2, r - 3, 0, TAU); c.fill();
    c.fillStyle = '#6c5490'; c.fillRect(x - 5, y - 6, 4, 2);
  }

  if (snap) for (const t of snap.tg || []) drawTele(c, t);

  // boss
  const bd = boss.data;
  if (bd) {
    const k = 1 - Math.exp(-dt * 14);
    boss.x += (boss.tx - boss.x) * k; boss.y += (boss.ty - boss.y) * k;
    const g = drawGrimm({ ...bd, fx: boss.fx, fy: boss.fy }, now, boss.moving);
    c.fillStyle = 'rgb(0 0 0 / 0.4)';
    c.beginPath(); c.ellipse(boss.x / LOW, boss.y / LOW + 4, boss.r / LOW + 2, boss.r / LOW * 0.6, 0, 0, TAU); c.fill();
    if (bd.st === 'wind') { c.fillStyle = `rgb(255 40 60 / ${0.25 + 0.15 * Math.sin(now * 20)})`; c.beginPath(); c.arc(boss.x / LOW, boss.y / LOW, boss.r / LOW + 4, 0, TAU); c.fill(); }
    const gx = Math.round(boss.x / LOW - g.width / 2), gy = Math.round(boss.y / LOW - g.height / 2);
    const rim = outlined(g, bd.rage ? '#ff7a1a' : '#8a76a8');
    for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) c.drawImage(rim, gx + dx, gy + dy);
    c.drawImage(g, gx, gy);
  }

  // projectiles
  if (snap) for (const [x, y] of snap.pr || []) {
    c.fillStyle = '#fff3b0'; c.fillRect(x / LOW - 1, y / LOW - 1, 3, 3);
    c.fillStyle = 'rgb(255 220 120 / 0.4)'; c.fillRect(x / LOW - 2, y / LOW - 2, 5, 5);
  }

  // players, sorted by y so lower ones overlap upper ones
  const list = [...ents.entries()].map(([id, e]) => {
    if (id === meId && pred.ready) { e.x = pred.x; e.y = pred.y; }
    else { const k = 1 - Math.exp(-dt * 12); e.x += (e.tx - e.x) * k; e.y += (e.ty - e.y) * k; }
    return [id, e];
  }).sort((a, b) => a[1].y - b[1].y);
  for (const [id, e] of list) {
    const s = e.s, r = roster.get(id);
    if (!s || !r) continue;
    const isMe = id === meId;
    const [ffx, ffy] = isMe ? facing : [s.fx, s.fy];
    const { v, flip } = viewOf(ffx, ffy);
    const moving = isMe ? (moveDir()[0] || moveDir()[1]) : s.mv;
    if (moving) e.walk += dt * 9;
    let frame = moving ? [0, 1, 2, 3][Math.floor(e.walk) % 4] : 0;
    if ((isMe && attackAnim > 0) || (!isMe && s.a === 'attack')) frame = 4;
    const spr = charSprite(r.body, r.pal, v, frame);
    const x = Math.round(e.x / LOW), y = Math.round(e.y / LOW);
    c.fillStyle = 'rgb(0 0 0 / 0.4)'; c.beginPath(); c.ellipse(x, y + 1, 5, 2, 0, 0, TAU); c.fill();
    if (isMe) { c.strokeStyle = 'rgb(199 139 255 / 0.8)'; c.beginPath(); c.ellipse(x, y + 1, 7, 3, 0, 0, TAU); c.stroke(); }
    c.save();
    if (s.dn) {
      c.globalAlpha = 0.6; c.filter = 'grayscale(1)';
      c.translate(x, y - 3); c.rotate(Math.PI / 2); c.drawImage(spr, -6, -8);
    } else {
      if (s.rl || (isMe && pred.motion)) c.globalAlpha = 0.55;
      const bob = frame === 1 || frame === 3 ? -1 : 0;
      c.translate(x, y + bob);
      if (flip) c.scale(-1, 1);
      c.drawImage(spr, -6, -15);
    }
    c.restore();
  }
  drawFx(c, dt);

  // upscale
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.fillStyle = '#0d0a14'; ctx.fillRect(0, 0, view.width, view.height);
  ctx.imageSmoothingEnabled = false;
  let sx = 0, sy = 0;
  if (shake > 0) { shake -= dt; sx = (Math.random() - 0.5) * 10 * shake * 4; sy = (Math.random() - 0.5) * 10 * shake * 4; }
  ctx.drawImage(low, ox + sx, oy + sy, W * scale, H * scale);

  // full-res overlay: names, mini bars, numbers
  const dpr = devicePixelRatio || 1;
  ctx.textAlign = 'center';
  ctx.font = `600 ${Math.round(11 * dpr)}px "Pixelify Sans", sans-serif`;
  for (const [id, e] of list) {
    const s = e.s, r = roster.get(id);
    if (!s || !r) continue;
    const X = ox + e.x * scale, Y = oy + (e.y - 36) * scale;
    ctx.fillStyle = '#000a'; ctx.fillText(r.name, X + 1, Y + 1);
    ctx.fillStyle = id === meId ? '#e3c8ff' : '#ece6f7'; ctx.fillText(r.name, X, Y);
    if (id !== meId) {
      const w = 28 * scale, h = 3 * scale;
      ctx.fillStyle = '#000'; ctx.fillRect(X - w / 2 - 1, Y + 3, w + 2, h + 2);
      ctx.fillStyle = '#e0434e'; ctx.fillRect(X - w / 2, Y + 4, w * (s.hp / s.mhp), h);
    }
  }
  for (let i = texts.length - 1; i >= 0; i--) {
    const t = texts[i];
    t.t += dt;
    if (t.t >= t.d) { texts.splice(i, 1); continue; }
    const p = t.t / t.d;
    const X = ox + (t.x + t.vx * p) * scale, Y = oy + (t.y - 30 * p) * scale;
    ctx.globalAlpha = 1 - p * p;
    ctx.font = `700 ${Math.round(t.size * dpr * (p < 0.12 ? 1.3 : 1))}px "Pixelify Sans", sans-serif`;
    ctx.fillStyle = '#000'; ctx.fillText(t.n, X + 2, Y + 2);
    ctx.fillStyle = t.col; ctx.fillText(t.n, X, Y);
    ctx.globalAlpha = 1;
  }
  // joystick
  if (joy.id !== null) {
    ctx.strokeStyle = 'rgb(255 255 255 / .35)'; ctx.lineWidth = 3 * dpr;
    ctx.beginPath(); ctx.arc(joy.ox * dpr, joy.oy * dpr, 45 * dpr, 0, TAU); ctx.stroke();
    ctx.fillStyle = 'rgb(255 255 255 / .35)';
    const dx = joy.x - joy.ox, dy = joy.y - joy.oy, l = Math.min(45, Math.hypot(dx, dy)) / (Math.hypot(dx, dy) || 1);
    ctx.beginPath(); ctx.arc((joy.ox + dx * l) * dpr, (joy.oy + dy * l) * dpr, 18 * dpr, 0, TAU); ctx.fill();
  }
}

// ---------------------------------------------------------------- loop
let last = performance.now();
function frame(t) {
  const dt = Math.min(0.05, (t - last) / 1000);
  last = t; now = t / 1000;
  fps = fps * 0.95 + (1 / Math.max(dt, 1e-3)) * 0.05;
  if (ws && snap) {
    attackAnim -= dt;
    predict(dt);
    sendInput(now);
  }
  if (W) render(dt);
  if (Math.floor(now * 2) !== Math.floor((now - dt) * 2)) $('debug').firstChild && ($('debug').firstChild.textContent = `${Math.round(fps)} fps · ${snap ? snap.p.length : 0} players · `);
  requestAnimationFrame(frame);
}

// ---------------------------------------------------------------- lobby
let allCards = [], chosen = localStorage.getItem('arena.card') || '';
$('name').value = localStorage.getItem('arena.name') || '';

async function loadLobby() {
  allCards = await (await fetch('/api/cards')).json();
  renderGrid();
  const dbg = $('debug');
  dbg.innerHTML = '<span></span>';
  const sel = document.createElement('select');
  sel.innerHTML = '<option value="">Change boss…</option>' + allCards.filter((c) => c.type === 'grimm').map((c) => `<option value="${c.id}">${esc(c.name)} (${c.body})</option>`).join('');
  sel.onchange = () => { if (sel.value) fetch('/api/boss?id=' + sel.value); sel.value = ''; sel.blur(); };
  dbg.appendChild(sel);
}

function renderGrid() {
  const q = $('search').value.toLowerCase();
  const grid = $('grid');
  grid.innerHTML = '';
  for (const c of allCards) {
    if (c.type === 'grimm') continue;
    if (q && !c.name.toLowerCase().includes(q)) continue;
    const b = document.createElement('button');
    b.className = c.id === chosen ? 'sel' : '';
    b.innerHTML = `<img loading="lazy" src="/img/${c.id}/icon" alt="">${esc(c.name)}<span class="tag">${c.body}</span>`;
    b.onclick = () => { chosen = c.id; renderGrid(); $('join').disabled = false; };
    grid.appendChild(b);
  }
  $('join').disabled = !chosen;
}
$('search').oninput = renderGrid;
$('join').onclick = () => {
  const name = $('name').value.trim() || 'Huntsman';
  localStorage.setItem('arena.name', name);
  localStorage.setItem('arena.card', chosen);
  $('lobby').classList.add('hidden');
  $('hud').classList.remove('hidden');
  connect(name, chosen);
};

resize();
loadLobby();
requestAnimationFrame(frame);
