/* ASCII evidence renderers.
 * Every plot here is computed from numbers the engine returned. Nothing is
 * decorative: a bar's length is a rate, a bracket's span is an interval.
 */

const pad = (s, n) => String(s).padEnd(n, " ");
const padL = (s, n) => String(s).padStart(n, " ");
const pct = (v, d = 1) => `${v >= 0 ? "+" : ""}${(v * 100).toFixed(d)}%`;

/* Horizontal bar scaled to max. */
export function bar(value, max, width = 28) {
  const filled = max > 0 ? Math.max(0, Math.min(width, Math.round((value / max) * width))) : 0;
  return "█".repeat(filled) + "░".repeat(width - filled);
}

/* One line per arm: identities, conversions, rate, and a bar. */
export function armLines(arms, controlKey = "control") {
  const keys = Object.keys(arms).sort((a, b) => (a === controlKey ? -1 : b === controlKey ? 1 : a.localeCompare(b)));
  const maxMean = Math.max(...keys.map((k) => arms[k].mean));
  const lines = [];
  for (const k of keys) {
    const a = arms[k];
    lines.push(`${pad(k, 9)} n=${padL(a.n, 5)}  conv=${padL(Math.round(a.total), 4)}  ${bar(a.mean, maxMean, 24)} ${padL((a.mean * 100).toFixed(1), 5)}%`);
  }
  return lines;
}

/* An interval on a shared axis, with a marker at zero when it is in range.
 *   -50%  ·······[═══════◆═════]··········┊·· +300%
 * lo, hi, point are fractions (0.5 = +50%). */
export function intervalLine(lo, hi, point, { min = -0.5, max = 3, width = 44 } = {}) {
  const idx = (v) => Math.max(0, Math.min(width - 1, Math.round(((v - min) / (max - min)) * (width - 1))));
  const cells = Array(width).fill("·");
  const zero = idx(0);
  const a = idx(lo), b = idx(hi), p = idx(point);
  for (let i = a; i <= b; i++) cells[i] = "═";
  cells[a] = "[";
  cells[b] = "]";
  cells[p] = "◆";
  if (cells[zero] === "·") cells[zero] = "┊";
  return cells.join("");
}

/* Pull a bracketed interval and tolerance from one of the engine's reason strings. */
export function parseGuardrail(reasons) {
  for (const text of reasons || []) {
    const m = /guardrail metric (\S+) moved the wrong way: \[([+-][\d,.]+)%, ([+-][\d,.]+)%\] vs tolerance ([\d.]+)%/.exec(text);
    if (m) {
      const n = (s) => parseFloat(s.replace(/,/g, "")) / 100;
      return { metric: m[1], lo: n(m[2]), hi: n(m[3]), tol: n(m[4]) };
    }
  }
  return null;
}

export const fmt = { pct, pad, padL };

/* Check rows: PASS  name        detail */
export function checkLines(checks) {
  return checks.map((c) => `${pad(c.status.toUpperCase(), 5)} ${pad(c.name, 15)} ${c.detail}`);
}

const escape = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

/* The evidence block for one case, as HTML for a <pre>. Every value from the
 * engine is escaped; the only raw markup is the colour spans written here. */
export function evidenceHtml(c) {
  const v = c.verdict, L = [];
  armLines(v.arms || {}).forEach((l) => L.push(escape(l)));
  const inf = v.inference || {};
  for (const k of Object.keys(inf)) {
    const i = inf[k];
    const lo = Math.min(-0.25, i.ci_low - 0.1), hi = Math.max(0.5, i.ci_high * 1.1);
    const crosses = i.ci_low <= 0 && i.ci_high >= 0;
    L.push("");
    L.push(escape(`${pad(k, 9)} lift ${pct(i.lift)}   95% [${pct(i.ci_low)}, ${pct(i.ci_high)}]   chance to win ${(i.chance_to_win * 100).toFixed(1)}%`));
    L.push(`<span class="t-${crosses ? "warn" : "go"}">${escape("          " + intervalLine(i.ci_low, i.ci_high, i.lift, { min: lo, max: hi }))}</span>`);
    const left = pct(lo, 0), right = pct(hi, 0);
    L.push(`<span class="t-dim">${escape(`          ${left}${" ".repeat(Math.max(1, 44 - left.length - right.length))}${right}   ┊ = no change`)}</span>`);
  }
  const g = parseGuardrail(v.reasons);
  if (g) {
    const lo = Math.min(-0.25, g.lo - 0.1), hi = Math.max(g.hi * 1.05, g.tol + 0.5);
    L.push("");
    L.push(escape(`guardrail ${g.metric}   95% [${pct(g.lo)}, ${pct(g.hi)}]   tolerance ${(g.tol * 100).toFixed(1)}% (┊)`));
    L.push(`<span class="t-stop">${escape("          " + intervalLine(g.lo, g.hi, (g.lo + g.hi) / 2, { min: lo, max: hi }))}</span>`);
  }
  if (typeof v.srm_p === "number") L.push("", `<span class="t-dim">${escape(`sample ratio p = ${v.srm_p.toFixed(4)}   as of ${v.as_of || "n/a"}`)}</span>`);
  // One block per line so a viewer can reveal the evidence line by line.
  return L.map((line) => `<span class="ln">${line}</span>`).join("");
}
