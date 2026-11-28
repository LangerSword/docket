import { ReleaseLine } from "./pixel.js";
import { evidenceHtml, parseGuardrail, fmt } from "./ascii.js";
import { verify } from "./attest.js";

const $ = (id) => document.getElementById(id);
const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
const g = window.gsap;
const KIND = { winner: "go", losing: "stop", guardrail: "stop", broken: "stop", inconclusive: "warn", collecting: "warn", unreachable: "warn" };

/* ---------- hero: the refusal, drawn live ---------- */
const canvas = $("hero-line");
const line = new ReleaseLine(canvas, { reduced });
line.start();
let rz = 0;
new ResizeObserver(() => { clearTimeout(rz); rz = setTimeout(() => line.resize(), 120); }).observe(canvas.parentElement);

/* One load director: the word rises letter by letter, then the rest settles.
 * Everything is visible at rest, so a script failure leaves a finished page. */
const word = document.querySelector(".h1-word");
if (g && !reduced && word) {
  const text = word.textContent;
  word.setAttribute("aria-label", text);
  word.textContent = "";
  for (const c of text) {
    const s = document.createElement("span");
    s.className = "ch"; s.setAttribute("aria-hidden", "true"); s.textContent = c;
    word.appendChild(s);
  }
  const ease = "power4.out";
  const tl = g.timeline({ defaults: { ease } });
  tl.from(".h1-word .ch", { yPercent: 32, opacity: 0.35, duration: 0.7, stagger: 0.045 }, 0)
    .from(".eyebrow, .lede, .cta", { y: 14, opacity: 0, duration: 0.6, stagger: 0.08 }, 0.25)
    .from(".hero-line", { opacity: 0, duration: 0.6 }, 0.3)
    .from(".rail li", { y: 8, opacity: 0, duration: 0.45, stagger: 0.06 }, 0.7);
  setTimeout(() => tl.progress(1), 3200); // safety net: never leave content mid-tween
}

/* ---------- evidence: the recorded docket, rendered by the console's own code ---------- */
fetch("app/demo.json").then((r) => r.json()).then((demo) => {
  const cases = demo.release.cases;
  const pick = (i) => {
    const c = cases[i];
    [0, 1].forEach((k) => { const t = $("ev-tab-" + k); t.setAttribute("aria-selected", String(k === i)); t.tabIndex = k === i ? 0 : -1; });
    $("ev-pane").setAttribute("aria-labelledby", "ev-tab-" + i);
    $("ev-title").textContent = `#${c.id} ${c.label}`;
    const chip = $("ev-chip");
    chip.className = "chip is-" + (KIND[c.state] || "warn");
    chip.querySelector("b").textContent = c.state;
    $("ev-pre").innerHTML = evidenceHtml(c); // evidenceHtml escapes every engine value
  };
  cases.slice(0, 2).forEach((c, i) => {
    const t = $("ev-tab-" + i);
    t.textContent = `#${c.id} ${c.label}`;
    t.addEventListener("click", () => pick(i));
    t.addEventListener("keydown", (e) => { if (e.key === "ArrowRight" || e.key === "ArrowLeft") { e.preventDefault(); pick(1 - i); $("ev-tab-" + (1 - i)).focus(); } });
  });
  pick(cases.length > 1 ? 1 : 0); // lead with the refusal
  $("ev-src").textContent = demo.source;
  const refused = cases.find((c) => parseGuardrail(c.verdict.reasons));
  if (refused) {
    const gr = parseGuardrail(refused.verdict.reasons);
    $("hero-cap").textContent = `Case #${refused.id} (${refused.label}) failed its guardrail: ${gr.metric} moved ${fmt.pct(gr.lo)} to ${fmt.pct(gr.hi)} against a ${fmt.pct(gr.tol)} tolerance. The belt stops. The release is refused.`;
  }
}).catch(() => { $("ev-src").textContent = "The recorded docket could not be loaded."; });

/* ---------- the record: edit a digit, watch it refuse ---------- */
let sample = "";
const text = $("tamper-text"), out = $("tamper-out");
fetch("app/sample-record.json").then((r) => r.text()).then((t) => { sample = t.trim(); text.value = sample; });
const say = (ok, msg) => { out.textContent = (ok ? "Valid: " : "Refused: ") + msg; out.className = "verdict-out " + (ok ? "is-go" : "is-stop"); };
$("tamper-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  let rec;
  try { rec = JSON.parse(text.value); } catch { out.textContent = "Refused: the text is not valid JSON."; out.className = "verdict-out is-stop"; return; }
  const key = $("tamper-key").value;
  if (!key) { out.textContent = "Enter a signing key."; out.className = "verdict-out is-stop"; return; }
  const r = await verify(rec, key);
  say(r.ok, r.message);
});
$("tamper-edit").addEventListener("click", () => {
  const m = /("lift":\s*)(-?\d+\.\d+)/.exec(text.value);
  if (!m) return;
  const bumped = (parseFloat(m[2]) + 0.1).toFixed(m[2].split(".")[1].length);
  const at = m.index + m[1].length;
  text.value = text.value.slice(0, at) + bumped + text.value.slice(at + m[2].length);
  text.focus(); text.setSelectionRange(at, at + bumped.length);
  $("tamper-form").requestSubmit();
});
$("tamper-reset").addEventListener("click", () => { text.value = sample; out.textContent = ""; out.className = "verdict-out"; });

/* ---------- copy buttons ---------- */
document.querySelectorAll("[data-copy]").forEach((b) => b.addEventListener("click", async () => {
  const label = b.querySelector(".copy-label"), was = label.textContent;
  try { await navigator.clipboard.writeText(b.dataset.copy); label.textContent = "Copied"; } catch { label.textContent = "Select and copy from the page"; }
  setTimeout(() => { label.textContent = was; }, 1800);
}));

/* ---------- scroll reveals: content starts visible; a missed trigger costs nothing ---------- */
if (g && g.ScrollTrigger && !reduced) {
  g.registerPlugin(g.ScrollTrigger);
  g.defaults({ ease: "power4.out" });
  g.ScrollTrigger.batch(".evidence > *, .states > *, .record > *, .install > *", {
    start: "top 88%", once: true,
    onEnter: (els) => g.fromTo(els, { y: 22, opacity: 0.001 }, { y: 0, opacity: 1, duration: 0.7, stagger: 0.1, overwrite: true, clearProps: "transform,opacity" }),
  });
  setTimeout(() => g.set(".evidence > *, .states > *, .record > *, .install > *", { clearProps: "transform,opacity" }), 6000);
}
