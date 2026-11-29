import { ReleaseLine } from "./pixel.js";
import { evidenceHtml, parseGuardrail, fmt } from "./ascii.js";
import { verify } from "./attest.js";

const $ = (id) => document.getElementById(id);
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
const finePointer = matchMedia("(hover: hover) and (pointer: fine)").matches;
const g = window.gsap, ST = window.ScrollTrigger;
const motion = !!(g && ST && !reduced);
const KIND = { winner: "go", losing: "stop", guardrail: "stop", broken: "stop", inconclusive: "warn", collecting: "warn", unreachable: "warn" };
const navH = () => document.querySelector(".nav").offsetHeight;
if (motion) g.registerPlugin(ST);

/* ---------- hero: the refusal, drawn live ---------- */
const canvas = $("hero-line");
const line = new ReleaseLine(canvas, { reduced });
line.start();
let rz = 0;
new ResizeObserver(() => { clearTimeout(rz); rz = setTimeout(() => line.resize(), 120); }).observe(canvas.parentElement);

/* One load director: the word settles into place, then the rest follows. The
 * heading keeps its real text node, and everything is visible at rest, so a
 * script failure leaves a finished page. */
if (motion) {
  const tl = g.timeline({ defaults: { ease: "power4.out" } });
  tl.from(".h1-word", { yPercent: 14, opacity: 0.4, letterSpacing: "0.07em", duration: 0.9 }, 0)
    .from(".eyebrow, .lede, .cta", { y: 14, opacity: 0, duration: 0.6, stagger: 0.08 }, 0.2)
    .from(".hero-line", { opacity: 0, duration: 0.6 }, 0.3)
    .from(".rail li", { y: 8, opacity: 0, duration: 0.45, stagger: 0.06 }, 0.6);
  setTimeout(() => tl.progress(1), 3200); // safety net: never leave content mid-tween
}

/* ---------- the gate: scroll is the clock ----------
 * A tall wrapper holds a sticky stage. Progress through the wrapper maps onto
 * the pixel scene's own timeline, five equal stages, each landing on a moment
 * the scene already has (a crate reaching the scanner, the shutter, the stamp).
 * Progress is read from scroll position, so a jump, an anchor or a restored
 * scroll lands on the right stage without replaying anything. */
const gate = $("gate");
const NAMES = ["Audit", "Case clears", "Guardrail fails", "Refused", "Signed"];
const steps = [...document.querySelectorAll("#gate-steps li")];
const gl = new ReleaseLine($("gate-canvas"), { reduced: true });
let marks = [];
const retime = () => {
  const m = gl.moments();
  marks = [0, m.t1, m.t2, m.shutter, m.impact, m.end];
};
retime();
const timeFor = (p) => {
  const x = clamp(p, 0, 0.99999) * 5, i = Math.floor(x);
  return marks[i] + (marks[i + 1] - marks[i]) * (x - i);
};
let stage = -1;
function paintStage(p) {
  const i = Math.min(4, Math.floor(clamp(p, 0, 1) * 5));
  if (i !== stage) {
    stage = i;
    steps.forEach((li, k) => { li.classList.toggle("is-on", k === i); li.classList.toggle("is-done", k < i); });
    $("gate-stage").textContent = `Stage ${String(i + 1).padStart(2, "0")} / 05`;
    $("gate-name").textContent = NAMES[i];
  }
  $("gate-fill").style.transform = `scaleX(${clamp(p, 0, 1).toFixed(4)})`;
}
let gp = 1, shown = 1, drawn = -1;
if (motion) {
  gate.classList.add("is-scrub", "is-live");
  ST.create({
    trigger: gate, start: () => `top ${navH()}`, end: "bottom bottom", invalidateOnRefresh: true,
    onUpdate: (s) => { gp = s.progress; }, onRefresh: (s) => { gp = s.progress; },
  });
  g.ticker.add(() => {
    shown += (gp - shown) * 0.16;
    if (Math.abs(gp - shown) < 0.0004) shown = gp;
    if (shown !== drawn) { drawn = shown; gl.draw(timeFor(shown)); paintStage(shown); }
  });
  gp = 0; shown = 0; // the first frame is stage one; the trigger corrects it on its first refresh
} else {
  gl.draw(marks[5]); paintStage(1); // static: the finished state, every step readable
}
let gz = 0;
new ResizeObserver(() => { clearTimeout(gz); gz = setTimeout(() => { gl.resize(); retime(); drawn = -1; if (!motion) gl.draw(marks[5]); }, 120); }).observe($("gate-canvas").parentElement);

/* ---------- evidence: the recorded docket, rendered by the console's own code ---------- */
let evShown = false;
function revealLines() {
  if (!motion || !evShown) return;
  g.fromTo("#ev-pre .ln", { opacity: 0, x: -10 }, { opacity: 1, x: 0, duration: 0.45, stagger: 0.05, ease: "power3.out", clearProps: "opacity,transform" });
}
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
    revealLines();
  };
  cases.slice(0, 2).forEach((c, i) => {
    const t = $("ev-tab-" + i);
    t.textContent = `#${c.id} ${c.label}`;
    t.addEventListener("click", () => pick(i));
    t.addEventListener("keydown", (e) => { if (e.key === "ArrowRight" || e.key === "ArrowLeft") { e.preventDefault(); pick(1 - i); $("ev-tab-" + (1 - i)).focus(); } });
  });
  pick(cases.length > 1 ? 1 : 0); // lead with the refusal
  $("ev-src").textContent = demo.source;

  // The hero slip is the recorded docket itself. Nothing on it is typed in.
  const doneCount = cases.filter((c) => c.state === "winner").length;
  $("hs-release").textContent = demo.release.release;
  $("hs-state").textContent = demo.release.state.toUpperCase();
  $("hs-exit").textContent = String(demo.release.exit_code);
  $("hs-cleared").textContent = `${doneCount} of ${cases.length}`;
  fetch("app/sample-record.json").then((r) => r.json()).then((rec) => {
    $("hs-key").textContent = `${rec.signature.alg} / ${rec.signature.key_id}`;
    $("hero-slip").hidden = false;
  }).catch(() => { $("hs-key").textContent = "unsigned"; $("hero-slip").hidden = false; });

  // The same recorded numbers narrate the gate and caption the hero.
  const cleared = cases.find((c) => c.state === "winner");
  const refused = cases.find((c) => parseGuardrail(c.verdict.reasons));
  const lead = (c) => { const k = Object.keys(c.verdict.inference)[0], i = c.verdict.inference[k]; return { k, i }; };
  if (cleared) {
    const { k, i } = lead(cleared);
    $("g2-title").textContent = `#${cleared.id} ${cleared.label} clears`;
    $("g2-text").textContent = `${k}: lift ${fmt.pct(i.lift)}, 95% interval [${fmt.pct(i.ci_low)}, ${fmt.pct(i.ci_high)}], chance to win ${(i.chance_to_win * 100).toFixed(1)}%. Its audit and guardrails pass.`;
  }
  if (refused) {
    const gr = parseGuardrail(refused.verdict.reasons), { k, i } = lead(refused);
    $("g3-title").textContent = `#${refused.id} ${refused.label} fails its guardrail`;
    $("g3-text").textContent = `${k} wins on the primary metric (lift ${fmt.pct(i.lift)}), then ${gr.metric} moves ${fmt.pct(gr.lo)} to ${fmt.pct(gr.hi)} against a ${(gr.tol * 100).toFixed(1)}% tolerance.`;
    $("hero-cap").textContent = `Case #${refused.id} (${refused.label}) failed its guardrail: ${gr.metric} moved ${fmt.pct(gr.lo)} to ${fmt.pct(gr.hi)} against a ${(gr.tol * 100).toFixed(1)}% tolerance. The belt stops. The release is refused.`;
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

/* ---------- scroll system: smooth scroll, progress belt, reveals, skew, wordmark ---------- */
let lenis = null;
if (motion && finePointer && window.Lenis) {
  lenis = new window.Lenis({ lerp: 0.1, smoothWheel: true });
  lenis.on("scroll", ST.update);
  g.ticker.add((t) => lenis.raf(t * 1000));
  g.ticker.lagSmoothing(0);
  document.documentElement.classList.add("has-lenis");
  window.__lenis = lenis;
}
// Anchors: with Lenis the jump is eased; without it the browser's own anchor scroll runs.
document.querySelectorAll('a[href^="#"]').forEach((a) => a.addEventListener("click", (e) => {
  const id = a.getAttribute("href").slice(1);
  const target = id && id !== "top" ? document.getElementById(id) : null;
  if (!lenis || (id && id !== "top" && !target)) return;
  e.preventDefault();
  lenis.scrollTo(target || 0, { offset: target ? -(navH() + 8) : 0, duration: 1.2 });
  history.replaceState(null, "", id ? "#" + id : location.pathname);
}));

if (motion) {
  // the page is a conveyor: a crate rides the nav rule as you read
  const fill = document.querySelector(".belt-fill"), crate = document.querySelector(".belt-crate");
  ST.create({ start: 0, end: "max", onUpdate: (s) => {
    fill.style.transform = `scaleX(${s.progress.toFixed(4)})`;
    crate.style.transform = `translateX(${(s.progress * (innerWidth - 10)).toFixed(1)}px)`;
  } });

  // hero drifts away at its own pace
  g.to(".hero-line", { yPercent: -8, ease: "none", scrollTrigger: { trigger: ".hero", start: "top top", end: "bottom top", scrub: true } });
  g.to(".hero-copy", { yPercent: -4, ease: "none", scrollTrigger: { trigger: ".hero", start: "top top", end: "bottom top", scrub: true } });

  // the big type leans into the scroll and settles when it stops
  const lean = g.utils.toArray(".h1-word, .foot-big").map((el) => g.quickTo(el, "skewY", { duration: 0.5, ease: "power3.out" }));
  ST.create({ onUpdate: (s) => { const v = clamp(s.getVelocity() / -260, -5, 5); lean.forEach((f) => f(v)); } });
  ST.addEventListener("scrollEnd", () => lean.forEach((f) => f(0)));

  // the wordmark rises into place as the footer arrives
  g.fromTo(".foot-big", { yPercent: 38 }, { yPercent: 0, ease: "none", scrollTrigger: { trigger: ".foot", start: "top bottom", end: "bottom bottom", scrub: true } });

  // reveals: visible at rest, hidden only once we are watching, and a net for anything we skip
  const targets = [".evidence .ev-copy", ".ev-panel", ".st-head", ".st-table tbody tr", ".rec-copy", ".rec-box", ".in-head", ".in-grid article", ".demo"]
    .flatMap((s) => [...document.querySelectorAll(s)]);
  const show = (els) => {
    const fresh = els.filter((el) => !el._shown);
    if (!fresh.length) return;
    fresh.forEach((el) => { el._shown = true; });
    g.to(fresh, { opacity: 1, y: 0, duration: 0.8, stagger: 0.08, ease: "power4.out", clearProps: "transform,opacity", overwrite: true });
    fresh.forEach((el) => {
      if (el.matches("tr")) { const chip = el.querySelector(".chip"); if (chip) g.fromTo(chip, { scale: 1.4, rotate: -5 }, { scale: 1, rotate: 0, duration: 0.4, ease: "back.out(2.4)", delay: 0.12, clearProps: "transform" }); }
      if (el.classList.contains("ev-panel")) { evShown = true; revealLines(); }
      const term = el.querySelector && el.querySelector("pre.term");
      if (term) g.fromTo(term, { clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0 0% 0 0)", duration: 1.0, ease: "steps(26)", delay: 0.2, clearProps: "clipPath" });
    });
  };
  const io = new IntersectionObserver((entries) => {
    const inView = entries.filter((e) => e.isIntersecting).map((e) => e.target);
    inView.forEach((el) => io.unobserve(el));
    show(inView);
  }, { rootMargin: "0px 0px -8% 0px", threshold: 0.01 });
  targets.forEach((el) => { g.set(el, { opacity: 0, y: 26 }); io.observe(el); });
  // A jump can carry the viewport past an element without it ever intersecting a frame.
  // Anything at or above the bottom of the viewport is shown, so nothing is left hidden.
  const net = setInterval(() => {
    const pending = targets.filter((el) => !el._shown);
    if (!pending.length) { clearInterval(net); return; }
    show(pending.filter((el) => el.getBoundingClientRect().top < innerHeight * 0.98));
  }, 600);
}

if (motion) {
  const refresh = () => ST.refresh();
  addEventListener("load", refresh);
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(refresh);
}
