/* Docket pixel engine.
 *
 * Everything on the release line is drawn procedurally on a logical pixel grid
 * and scaled by an integer factor, so no image asset exists and no pixel is
 * ever interpolated. The scene is a pure function of time: draw(t) paints the
 * same frame every time it is called with the same t, which is what lets the
 * verification harness render and inspect any moment.
 *
 * Colour roles match tokens.css: red refuses, green clears, amber warns.
 */

export const PAL = {
  field: "#0b1020",
  deep: "#121a33",
  line: "#2a3558",
  mid: "#5d6b9a",
  dim: "#939cba",
  shade: "#b9bfd2",
  ink: "#efe7d2",
  stop: "#ff5a36",
  stopDark: "#b13a20",
  go: "#5be39a",
  goDark: "#2f8a5c",
  warn: "#ffc24a",
  warnDark: "#a07a1f",
};

/* ---------- 5x7 bitmap font (caps, digits, a little punctuation) ---------- */
const G = {
  A: ["01110", "10001", "10001", "11111", "10001", "10001", "10001"],
  B: ["11110", "10001", "10001", "11110", "10001", "10001", "11110"],
  C: ["01110", "10001", "10000", "10000", "10000", "10001", "01110"],
  D: ["11110", "10001", "10001", "10001", "10001", "10001", "11110"],
  E: ["11111", "10000", "10000", "11110", "10000", "10000", "11111"],
  F: ["11111", "10000", "10000", "11110", "10000", "10000", "10000"],
  G: ["01110", "10001", "10000", "10111", "10001", "10001", "01111"],
  H: ["10001", "10001", "10001", "11111", "10001", "10001", "10001"],
  I: ["01110", "00100", "00100", "00100", "00100", "00100", "01110"],
  J: ["00111", "00010", "00010", "00010", "00010", "10010", "01100"],
  K: ["10001", "10010", "10100", "11000", "10100", "10010", "10001"],
  L: ["10000", "10000", "10000", "10000", "10000", "10000", "11111"],
  M: ["10001", "11011", "10101", "10101", "10001", "10001", "10001"],
  N: ["10001", "11001", "10101", "10011", "10001", "10001", "10001"],
  O: ["01110", "10001", "10001", "10001", "10001", "10001", "01110"],
  P: ["11110", "10001", "10001", "11110", "10000", "10000", "10000"],
  Q: ["01110", "10001", "10001", "10001", "10101", "10010", "01101"],
  R: ["11110", "10001", "10001", "11110", "10100", "10010", "10001"],
  S: ["01111", "10000", "10000", "01110", "00001", "00001", "11110"],
  T: ["11111", "00100", "00100", "00100", "00100", "00100", "00100"],
  U: ["10001", "10001", "10001", "10001", "10001", "10001", "01110"],
  V: ["10001", "10001", "10001", "10001", "10001", "01010", "00100"],
  W: ["10001", "10001", "10001", "10101", "10101", "11011", "10001"],
  X: ["10001", "10001", "01010", "00100", "01010", "10001", "10001"],
  Y: ["10001", "10001", "01010", "00100", "00100", "00100", "00100"],
  Z: ["11111", "00001", "00010", "00100", "01000", "10000", "11111"],
  0: ["01110", "10001", "10011", "10101", "11001", "10001", "01110"],
  1: ["00100", "01100", "00100", "00100", "00100", "00100", "01110"],
  2: ["01110", "10001", "00001", "00010", "00100", "01000", "11111"],
  3: ["11110", "00001", "00001", "01110", "00001", "00001", "11110"],
  4: ["00010", "00110", "01010", "10010", "11111", "00010", "00010"],
  5: ["11111", "10000", "11110", "00001", "00001", "10001", "01110"],
  6: ["00110", "01000", "10000", "11110", "10001", "10001", "01110"],
  7: ["11111", "00001", "00010", "00100", "01000", "01000", "01000"],
  8: ["01110", "10001", "10001", "01110", "10001", "10001", "01110"],
  9: ["01110", "10001", "10001", "01111", "00001", "00010", "01100"],
  " ": ["00000", "00000", "00000", "00000", "00000", "00000", "00000"],
  ".": ["00000", "00000", "00000", "00000", "00000", "01100", "01100"],
  "-": ["00000", "00000", "00000", "11111", "00000", "00000", "00000"],
  ":": ["00000", "01100", "01100", "00000", "01100", "01100", "00000"],
  "/": ["00001", "00010", "00010", "00100", "01000", "01000", "10000"],
  "+": ["00000", "00100", "00100", "11111", "00100", "00100", "00000"],
  "!": ["00100", "00100", "00100", "00100", "00100", "00000", "00100"],
  "%": ["11001", "11010", "00010", "00100", "01000", "01011", "10011"],
  "#": ["01010", "01010", "11111", "01010", "11111", "01010", "01010"],
};

export function textWidth(str, scale = 1) {
  return str.length ? (str.length * 6 - 1) * scale : 0;
}

export function drawText(ctx, str, x, y, color, scale = 1) {
  ctx.fillStyle = color;
  let cx = x;
  for (const ch of String(str).toUpperCase()) {
    const glyph = G[ch] || G[" "];
    for (let r = 0; r < 7; r++) {
      for (let c = 0; c < 5; c++) {
        if (glyph[r][c] === "1") ctx.fillRect(cx + c * scale, y + r * scale, scale, scale);
      }
    }
    cx += 6 * scale;
  }
}

/* ---------- primitives ---------- */
const px = (ctx, x, y, w, h, c) => { ctx.fillStyle = c; ctx.fillRect(Math.round(x), Math.round(y), w, h); };
const hash = (n) => { const s = Math.sin(n * 127.1 + 311.7) * 43758.5453; return s - Math.floor(s); };
const clamp01 = (v) => Math.max(0, Math.min(1, v));
const easeOut = (v) => 1 - Math.pow(1 - clamp01(v), 3);
const easeIn = (v) => Math.pow(clamp01(v), 2.2);

const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];

/* A 1px dithered rectangle: gives the ground and halos their stipple. */
function dither(ctx, x, y, w, h, color, level) {
  ctx.fillStyle = color;
  const thr = level * 16;
  for (let j = 0; j < h; j++) {
    for (let i = 0; i < w; i++) {
      if (BAYER[((y + j) & 3) * 4 + ((x + i) & 3)] < thr) ctx.fillRect(x + i, y + j, 1, 1);
    }
  }
}

/* ---------- the yard behind the belt ----------
 * Dithered sky bands, a far skyline of container stacks and two gantry cranes, all in low-contrast
 * tones so the foreground (crates, gate, board) stays the loudest thing. Deterministic: the same
 * width always draws the same yard. */
function drawBackdrop(ctx, W, by) {
  for (let i = 0; i < 6; i++) dither(ctx, 0, i * 7, W, 7, PAL.line, 0.2 - i * 0.03);
  // far container stacks
  let x = 3;
  for (let n = 0; x < W; n++) {
    const w = 12 + Math.floor(hash(n * 3.7) * 16), rows = 1 + Math.floor(hash(n * 9.1) * 3.2);
    for (let r = 0; r < rows; r++) {
      const yy = by - 9 * (r + 1), tone = hash(n * 5.3 + r) > 0.5 ? PAL.deep : "#0f1730";
      px(ctx, x, yy, w, 8, tone);
      px(ctx, x, yy, w, 1, PAL.line);
      for (let k = 2; k < w - 1; k += 4) px(ctx, x + k, yy + 3, 1, 3, hash(n * 2.1 + k + r) > 0.7 ? PAL.mid : "#161f3f");
    }
    x += w + 2 + Math.floor(hash(n * 1.9) * 6);
  }
  // two gantry cranes: mast, jib, a hanging line and a hook
  for (const f of [0.37, 0.7]) {
    const cx = Math.round(W * f), top = by - 62;
    px(ctx, cx, top, 3, 62, PAL.line);
    px(ctx, cx - 4, top + 14, 3, 48, PAL.line);
    px(ctx, cx - 4, top, 40, 3, PAL.line);
    for (let i = 0; i < 40; i += 6) px(ctx, cx - 4 + i, top + 3, 1, 3, PAL.line);
    px(ctx, cx + 28, top + 3, 1, 22, PAL.mid);
    px(ctx, cx + 26, top + 25, 5, 3, PAL.mid);
  }
}

/* ---------- sprites, drawn from rectangles ---------- */
export function drawCrate(ctx, x, y, o = {}) {
  const { verdict = null, held = false } = o; // verdict: "go" | "stop" | null
  const w = 20, h = 16;
  px(ctx, x, y, w, h, PAL.line);                 // outline
  px(ctx, x + 1, y + 1, w - 2, h - 2, PAL.shade); // shade body
  px(ctx, x + 1, y + 1, w - 2, 3, PAL.ink);       // lit lid
  for (const ry of [5, 9, 13]) px(ctx, x + 1, y + ry, w - 2, 1, PAL.dim); // planks
  for (let i = 0; i < 6; i++) {                    // cross brace
    px(ctx, x + 3 + i * 2, y + 5 + Math.round(i * 1.4), 2, 1, PAL.dim);
  }
  for (const [bx, by] of [[2, 2], [w - 4, 2], [2, h - 4], [w - 4, h - 4]]) px(ctx, x + bx, y + by, 2, 2, PAL.line);
  if (verdict === "go") {
    px(ctx, x + 6, y + 4, 8, 8, PAL.goDark);
    px(ctx, x + 7, y + 5, 6, 6, PAL.go);
    // tick
    px(ctx, x + 8, y + 8, 1, 1, PAL.field); px(ctx, x + 9, y + 9, 1, 1, PAL.field);
    px(ctx, x + 10, y + 8, 1, 1, PAL.field); px(ctx, x + 11, y + 7, 1, 1, PAL.field);
  } else if (verdict === "warn") {
    px(ctx, x + 1, y + 6, w - 2, 5, PAL.warnDark);
    px(ctx, x + 1, y + 7, w - 2, 3, PAL.warn);
    px(ctx, x + 9, y + 6, 2, 5, PAL.field);
  } else if (verdict === "stop") {
    px(ctx, x + 1, y + 6, w - 2, 5, PAL.stopDark);
    px(ctx, x + 1, y + 7, w - 2, 3, PAL.stop);
    for (let i = 0; i < 4; i++) { px(ctx, x + 4 + i * 4, y + 7, 2, 3, PAL.field); }
  }
  if (held) {
    px(ctx, x + 2, y - 7, 16, 6, PAL.warnDark);
    px(ctx, x + 3, y - 6, 14, 4, PAL.warn);
    drawText(ctx, "H", x + 8, y - 6, PAL.field, 1);
  }
}

export function drawBelt(ctx, x, y, w, offset) {
  px(ctx, x, y, w, 2, PAL.mid);                 // belt surface
  px(ctx, x, y + 2, w, 7, PAL.deep);            // belt body
  px(ctx, x, y + 9, w, 1, PAL.line);
  const o = ((Math.round(offset) % 8) + 8) % 8;
  for (let cx = x - 8 + o; cx < x + w; cx += 8) { // chevrons marching along the belt
    px(ctx, cx + 1, y + 3, 2, 1, PAL.mid); px(ctx, cx + 2, y + 4, 2, 1, PAL.mid); px(ctx, cx + 3, y + 5, 2, 1, PAL.mid);
    px(ctx, cx + 2, y + 6, 2, 1, PAL.mid); px(ctx, cx + 1, y + 7, 2, 1, PAL.mid);
  }
  for (let lx = x + 6; lx < x + w; lx += 26) px(ctx, lx, y + 10, 3, 14, PAL.line); // legs
}

export function drawGround(ctx, w, h, groundY) {
  px(ctx, 0, groundY, w, 1, PAL.line);
  dither(ctx, 0, groundY + 1, w, 3, PAL.line, 0.6);
  dither(ctx, 0, groundY + 4, w, 2, PAL.line, 0.25);
}

export function drawGate(ctx, gx, by, o = {}) {
  const { shutter = 0, lamps = ["off", "off", "off"], beam = null } = o;
  const open = 32;                 // opening between the posts
  const left = gx - open / 2 - 6;  // outer left
  const top = by - 56;
  const lampColor = { off: PAL.line, scan: PAL.warn, go: PAL.go, stop: PAL.stop };
  // posts
  for (const sx of [left, gx + open / 2]) {
    px(ctx, sx, top, 6, 56, PAL.line);
    px(ctx, sx + 1, top + 1, 2, 54, PAL.mid);
    px(ctx, sx + 4, top + 1, 1, 54, PAL.deep);
  }
  // lintel and lamps
  px(ctx, left - 2, top - 8, open + 16, 9, PAL.line);
  px(ctx, left - 1, top - 7, open + 14, 2, PAL.mid);
  lamps.forEach((state, i) => {
    const lx = left + 5 + i * 14;
    const c = lampColor[state];
    px(ctx, lx, top - 5, 8, 5, PAL.field);
    px(ctx, lx + 1, top - 4, 6, 3, c);
    if (state !== "off") px(ctx, lx + 1, top - 4, 6, 1, PAL.ink);
  });
  // scan beam
  if (beam) {
    const bx = Math.round(beam.x);
    px(ctx, bx, beam.y0, 1, beam.y1 - beam.y0, PAL.warn);
    dither(ctx, bx - 4, beam.y0, 4, beam.y1 - beam.y0, PAL.warn, 0.4);
  }
  // shutter slats drop from the lintel across the opening
  if (shutter > 0) {
    const depth = Math.round((by - top) * shutter);
    for (let i = 0; i < open; i += 4) {
      px(ctx, gx - open / 2 + i, top, 3, depth, PAL.shade);
      px(ctx, gx - open / 2 + i, top, 1, depth, PAL.ink);
      px(ctx, gx - open / 2 + i + 3, top, 1, depth, PAL.line);
    }
    px(ctx, gx - open / 2, top + depth - 2, open, 2, PAL.stopDark);
  }
}

export function drawFlag(ctx, x, y, wave) {
  px(ctx, x, y, 2, 40, PAL.mid);
  px(ctx, x - 2, y + 38, 6, 2, PAL.line);
  const w = wave ? 1 : 0;
  px(ctx, x + 2, y + 1, 14, 3, PAL.ink);
  px(ctx, x + 2, y + 4 + w, 13, 3, PAL.ink);
  px(ctx, x + 2, y + 7, 11 - w, 3, PAL.shade);
  px(ctx, x + 2, y + 10 + w, 8, 3, PAL.shade);
  px(ctx, x + 2, y + 13, 5, 2, PAL.dim);
}

export function drawToggle(ctx, x, y, on) {
  const w = 28, h = 14;
  const body = on ? PAL.goDark : PAL.line;
  px(ctx, x + 2, y, w - 4, h, body); px(ctx, x, y + 2, w, h - 4, body); px(ctx, x + 1, y + 1, w - 2, h - 2, body);
  px(ctx, x + 3, y + 1, w - 6, 2, on ? PAL.go : PAL.mid);
  const kx = on ? x + w - 12 : x + 2;
  px(ctx, kx, y + 2, 10, 10, PAL.ink); px(ctx, kx + 1, y + 1, 8, 12, PAL.ink); px(ctx, kx + 1, y + 3, 3, 3, PAL.shade);
}

export function drawStamp(ctx, x, y) { // x,y = top-left of the base's top; base sits below the handle
  px(ctx, x + 6, y, 6, 1, PAL.shade); px(ctx, x + 5, y + 1, 8, 2, PAL.shade);   // knob
  px(ctx, x + 4, y + 3, 10, 7, PAL.ink);  // handle
  px(ctx, x + 4, y + 3, 2, 7, PAL.shade);
  px(ctx, x + 7, y + 10, 4, 4, PAL.mid);  // neck
  px(ctx, x, y + 14, 18, 6, PAL.line);    // base plate
  px(ctx, x + 1, y + 14, 16, 2, PAL.mid);
  px(ctx, x + 1, y + 20, 16, 2, PAL.stopDark); // inked face
}

/* The manifest board: the docket itself, as the line sees it. */
function drawBoard(ctx, x, y, o = {}) {
  const { rows = [], stamped = 0, held = false } = o;
  const w = 92, h = 50;
  px(ctx, x, y, w, h, PAL.line);
  px(ctx, x + 1, y + 1, w - 2, h - 2, PAL.ink);
  px(ctx, x + 1, y + 1, w - 2, 7, PAL.shade);
  drawText(ctx, "RELEASE", x + 4, y + 1, PAL.field, 1);
  rows.forEach((row, i) => {
    const ry = y + 11 + i * 9;
    px(ctx, x + 4, ry, 5, 5, row.state === "go" ? PAL.goDark : row.state === "stop" ? PAL.stopDark : PAL.dim);
    px(ctx, x + 12, ry + 1, 30 + (i * 7) % 11, 1, PAL.dim);
    px(ctx, x + 12, ry + 3, 22 + (i * 5) % 9, 1, PAL.shade);
    drawText(ctx, row.mark || "", x + w - 16, ry - 1, row.state === "go" ? PAL.goDark : PAL.stopDark, 1);
  });
  if (stamped > 0) {
    // worn ink: a few deterministic gaps in the imprint
    const word = "REFUSED";
    const tx = x + 5, ty = y + 30;
    ctx.save();
    ctx.beginPath(); ctx.rect(x + 1, y + 27, w - 2, 21); ctx.clip();
    px(ctx, x + 2, y + 28, w - 4, 19, "rgba(255,99,71,0.12)");
    drawText(ctx, word, tx, ty, PAL.stop, 2);
    ctx.fillStyle = "#e9d9c4"; // worn ink: a few gaps aligned to the 2px glyph grid, so the letters stay whole
    for (let i = 0; i < 7; i++) {
      const gx = tx + 2 * Math.floor(hash(i * 3.1) * 41), gy = ty + 2 * Math.floor(hash(i * 7.7) * 7);
      ctx.fillRect(gx, gy, 2, 2);
    }
    ctx.restore();
    px(ctx, x + 1, y + 27, w - 2, 1, PAL.stopDark);
    px(ctx, x + 1, y + 47, w - 2, 1, PAL.stopDark);
  }
}

/* ---------- the release line scene ---------- */
const SPEED = 38;      // belt px per second
const DECEL = 0.7;     // seconds to stop
const BELT_H = 10;

export class ReleaseLine {
  constructor(canvas, opts = {}) {
    this.canvas = canvas;
    this.ctx = canvas.getContext("2d", { alpha: false });
    this.reduced = !!opts.reduced;
    this.rows = opts.rows || [
      { state: "go", mark: "OK" },
      { state: "stop", mark: "NO" },
    ];
    this.H = 108;
    this.t0 = performance.now();
    this.raf = 0;
    this.last = 0;
    this.visible = true;
    this.resize();
  }

  resize() {
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const cssW = Math.max(240, this.canvas.clientWidth || this.canvas.parentElement.clientWidth || 600);
    const target = cssW * dpr;
    this.scale = Math.max(1, Math.floor(target / 250)); // logical width never below 250: the board sits right of the gate
    this.W = Math.ceil(target / this.scale);
    this.canvas.width = this.W * this.scale;
    this.canvas.height = this.H * this.scale;
    this.canvas.style.height = `${(this.H * this.scale) / dpr}px`;
    this.ctx.imageSmoothingEnabled = false;
    this.layout();
    this.draw(this.loopStatic);
  }

  layout() {
    const W = this.W;
    this.gx = Math.max(100, Math.min(Math.round(W * 0.5), W - 130));
    this.by = this.H - 26;                   // belt top
    // time the belt runs before the failing crate is detected
    const entryX = -12;                      // crate 2 starts just off screen
    const stopX = this.gx - 34;              // where it halts, short of the gate
    this.td = Math.max(3.4, (stopX - entryX - (SPEED * DECEL) / 2) / SPEED);
    this.tHalt = this.td + DECEL;
    this.S = SPEED * this.td + (SPEED * DECEL) / 2;
    this.c2 = stopX - this.S;                // crate-2 centre at t=0
    this.c1 = this.c2 + 72;                  // crate 1 rides ahead
    this.tShutter = this.tHalt + 0.2;
    this.tStampDown = this.tHalt + 1.0;
    this.tImpact = this.tStampDown + 0.34;
    this.tFade = this.tImpact + 4.4;
    this.loop = this.tFade + 1.5;
    this.loopStatic = this.tImpact + 1.4;    // the frame the reduced-motion view shows
  }

  offset(t) {
    if (t <= this.td) return SPEED * t;
    if (t < this.tHalt) { const u = t - this.td; return SPEED * this.td + SPEED * u - (SPEED * u * u) / (2 * DECEL); }
    return this.S;
  }

  /* The moments the story turns on, for a viewer that drives time from scroll:
   * when each crate reaches the scanner, when the shutter is down, the stamp
   * lands, and the frame that holds the finished state. */
  moments() {
    const edge = this.gx - 46;
    const reach = (c) => {
      for (let t = 0; t < this.tHalt + 2; t += 0.02) if (c + this.offset(t) >= edge) return t;
      return this.tHalt;
    };
    return { t1: reach(this.c1), t2: reach(this.c2), shutter: this.tShutter + 0.35, impact: this.tImpact, end: this.loopStatic };
  }

  draw(tRaw) {
    const ctx = this.ctx, s = this.scale, W = this.W, H = this.H;
    const t = ((tRaw % this.loop) + this.loop) % this.loop;
    ctx.setTransform(s, 0, 0, s, 0, 0);
    ctx.imageSmoothingEnabled = false;

    // screen shake on impact
    let sx = 0, sy = 0;
    const since = t - this.tImpact;
    if (since >= 0 && since < 0.22) { sx = Math.round((hash(Math.floor(since * 40)) - 0.5) * 3); sy = Math.round(hash(Math.floor(since * 40) + 9) * 2); }
    ctx.fillStyle = PAL.field; ctx.fillRect(0, 0, W, H);
    ctx.save(); ctx.translate(sx, sy);

    const off = this.offset(t);
    const gx = this.gx, by = this.by;

    drawBackdrop(ctx, W, by);
    drawBelt(ctx, 0, by, W, off);
    drawGround(ctx, W, H, by + 24);
    drawFlag(ctx, 14, by - 40, Math.floor(t * 3) % 2 === 0);

    // crates ride the belt
    const x1 = this.c1 + off, x2 = this.c2 + off;
    const dissolve = clamp01((t - this.tFade) / 1.3);
    const scanSpan = [gx - 76, gx - 46];     // entry scanner zone, in front of the left post
    const scan1 = clamp01((x1 - scanSpan[0]) / (scanSpan[1] - scanSpan[0]));
    const scan2 = clamp01((x2 - scanSpan[0]) / (scanSpan[1] - scanSpan[0]));
    const v1 = scan1 >= 1 ? "go" : null;
    const v2 = scan2 >= 1 ? "stop" : null;

    const drawOne = (cx, verdict, held) => {
      if (cx < -24 || cx > W + 24) return;
      if (dissolve > 0.98) return;
      drawCrate(ctx, Math.round(cx - 10), by - 16, { verdict, held });
    };
    drawOne(x1, v1, t >= this.tHalt + 0.3);
    drawOne(x2, v2, false);

    // gate with its lamps and scan beam
    const beamFor = (cx, p) => (p > 0 && p < 1 ? { x: cx - 10 + p * 20, y0: by - 17, y1: by } : null);
    const beam = beamFor(x1, scan1) || beamFor(x2, scan2);
    const lamps = ["off", "off", "off"];
    if (beam) lamps[0] = "scan";
    if (v1) lamps[1] = "go";
    if (v2) lamps[2] = "stop";
    const shutter = easeOut((t - this.tShutter) / 0.55);
    drawGate(ctx, gx, by, { shutter, lamps, beam });

    // manifest board holds the docket
    const bx = gx + 34, byb = by - 76;
    const stamped = since >= 0.05 ? 1 : 0;
    const board = [
      { state: v1 ? "go" : "idle", mark: v1 ? "OK" : "" },
      { state: v2 ? "stop" : "idle", mark: v2 ? "NO" : "" },
    ];
    drawBoard(ctx, bx, byb, { rows: board, stamped });

    // stamp falls onto the board
    const down = clamp01((t - this.tStampDown) / (this.tImpact - this.tStampDown));
    const rise = clamp01((t - (this.tImpact + 0.28)) / 0.5);
    if (t >= this.tStampDown - 0.45) {
      const restY = -28, hitY = byb + 12;
      const prep = easeOut((t - (this.tStampDown - 0.45)) / 0.45);
      let yy = restY + 10 * prep - 10;
      if (t >= this.tStampDown) yy = restY + (hitY - restY) * easeIn(down);
      if (t >= this.tImpact + 0.28) yy = hitY + (restY - hitY) * easeOut(rise);
      drawStamp(ctx, bx + 37, Math.round(yy));
    }

    // ink flecks from the impact
    if (since >= 0 && since < 0.9) {
      for (let i = 0; i < 18; i++) {
        const a = hash(i * 2.3) * Math.PI * 2, v = 14 + hash(i * 5.1) * 34;
        const px0 = bx + 38 + Math.cos(a) * v * since;
        const py0 = byb + 22 + Math.sin(a) * v * since * 0.6 + 60 * since * since;
        ctx.fillStyle = hash(i * 9.9) > 0.4 ? PAL.stop : PAL.ink;
        ctx.fillRect(Math.round(px0), Math.round(py0), 1 + (i % 2), 1);
      }
    }
    ctx.restore();

    // dither dissolve resets the scene
    if (dissolve > 0) {
      const lvl = dissolve;
      ctx.fillStyle = PAL.field;
      const thr = lvl * 16;
      for (let y = 0; y < by + 11; y++) {
        for (let x = 0; x < W; x++) {
          if (BAYER[(y & 3) * 4 + (x & 3)] < thr) ctx.fillRect(x, y, 1, 1);
        }
      }
    }
  }

  start() {
    if (this.reduced) { this.draw(this.loopStatic); return; }
    this.t0 = performance.now();
    const tick = (now) => {
      this.raf = requestAnimationFrame(tick);
      if (!this.visible || document.hidden) return;
      if (now - this.last < 33) return; // pixel art reads best at about 30 fps
      this.last = now;
      this.draw((now - this.t0) / 1000);
    };
    this.raf = requestAnimationFrame(tick);
    if ("IntersectionObserver" in window) {
      this.io = new IntersectionObserver((e) => { this.visible = e[0].isIntersecting; }, { threshold: 0.01 });
      this.io.observe(this.canvas);
    }
  }

  stop() { cancelAnimationFrame(this.raf); if (this.io) this.io.disconnect(); }
}

/* Small helpers reused by the console. */
export function paintSprite(canvas, fn, w, h, scale) {
  canvas.width = w * scale; canvas.height = h * scale;
  const ctx = canvas.getContext("2d");
  ctx.imageSmoothingEnabled = false;
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  ctx.clearRect(0, 0, w, h);
  fn(ctx);
}


/* ---------- the real release, as pixels (console header) ----------
 * One crate per case on a short belt in front of the gate. Each crate carries
 * the verdict the engine returned; the shutter is closed when the aggregate is
 * blocked. Static: it is a readout, not a show. */
const VERDICT = { winner: "go", losing: "stop", guardrail: "stop", broken: "stop", inconclusive: "warn", collecting: "warn", unreachable: "warn" };

export function renderRelease(canvas, cases, aggregate) {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const cssW = Math.max(240, canvas.clientWidth || 600);
  const scale = Math.max(1, Math.floor((cssW * dpr) / 250));
  const W = Math.ceil((cssW * dpr) / scale), H = 88;
  canvas.width = W * scale; canvas.height = H * scale;
  canvas.style.height = `${(H * scale) / dpr}px`;
  const ctx = canvas.getContext("2d", { alpha: false });
  ctx.imageSmoothingEnabled = false;
  ctx.setTransform(scale, 0, 0, scale, 0, 0);
  ctx.fillStyle = PAL.field; ctx.fillRect(0, 0, W, H);
  const by = H - 22;
  drawBackdrop(ctx, W, by);
  drawBelt(ctx, 0, by, W, 0);
  drawGround(ctx, W, H, by + 24);
  const gx = Math.round(W * 0.74);
  const list = (cases || []).slice(0, 8);
  const blocked = aggregate === "blocked";
  const cleared = aggregate === "cleared";
  const lamps = ["off", "off", "off"];
  if (list.some((c) => VERDICT[c.state] === "go")) lamps[0] = "go";
  if (list.some((c) => VERDICT[c.state] === "warn")) lamps[1] = "scan";
  if (list.some((c) => VERDICT[c.state] === "stop")) lamps[2] = "stop";
  drawGate(ctx, gx, by, { shutter: blocked ? 1 : 0, lamps });
  const gap = 26;
  let cx = gx - 34 - gap * (list.length - 1);
  list.forEach((c, i) => {
    const x = Math.round(cx + i * gap);
    if (x < 6) return;
    const v = VERDICT[c.state] || "warn";
    drawCrate(ctx, x - 10, by - 16, { verdict: v, held: blocked && v !== "go" && i === list.length - 1 });
    drawText(ctx, "#" + c.id, x - 8, by + 12, v === "stop" ? PAL.stop : v === "go" ? PAL.go : PAL.warn, 1);
  });
  if (!list.length) drawText(ctx, "NO CASES", 8, 10, PAL.dim, 1);
  drawText(ctx, blocked ? "BLOCKED" : cleared ? "CLEARED" : "PENDING", 8, 8, blocked ? PAL.stop : cleared ? PAL.go : PAL.warn, 2);
}
