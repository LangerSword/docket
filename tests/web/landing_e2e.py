#!/usr/bin/env python3
"""Browser test for the landing page's scroll system.

Needs playwright (python) and the static site served. Configure with:
  DOCKET_E2E_SITE   site root, default http://127.0.0.1:8094

Checks, at desktop, with reduced motion, and on a touch phone:
  - each of the five gate stages lands at its scroll position, from a jump or a walk
  - a hard jump to the bottom leaves no reveal hidden
  - anchors clear the sticky nav
  - reduced motion and touch get the static or native behaviour
"""
import glob, json, os, sys
from playwright.sync_api import sync_playwright, expect

SITE = os.environ.get("DOCKET_E2E_SITE", "http://127.0.0.1:8094").rstrip("/")
results = []


def check(name, ok, detail=""):
    results.append((name, bool(ok), detail))
    print(("PASS " if ok else "FAIL ") + name + (f"  [{detail}]" if detail and not ok else ""))


def exe():
    for rev in ("1255", "1248", "1243", "1234"):
        h = glob.glob(os.path.expanduser(f"~/.cache/ms-playwright/chromium_headless_shell-{rev}/*/chrome-headless-shell"))
        if h:
            return h[0]


GATE_RANGE = """() => { const t = ScrollTrigger.getAll().find(x => x.trigger && x.trigger.id === 'gate');
  return t ? { start: t.start, end: t.end } : null; }"""
STATE = """() => ({
  stage: [...document.querySelectorAll('#gate-steps li')].findIndex(li => li.classList.contains('is-on')),
  done: document.querySelectorAll('#gate-steps li.is-done').length,
  readout: document.getElementById('gate-stage').textContent,
  name: document.getElementById('gate-name').textContent,
  fill: parseFloat((document.getElementById('gate-fill').style.transform.match(/scaleX\\(([\\d.]+)\\)/) || [0, 0])[1]),
})"""
RED = """() => { const c = document.getElementById('gate-canvas'); const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
  let n = 0; for (let i = 0; i < d.length; i += 4) if (d[i] > 230 && d[i + 1] > 70 && d[i + 1] < 130 && d[i + 2] > 45 && d[i + 2] < 100) n++; return n; }"""
REVEALS = """() => [".evidence .ev-copy", ".ev-panel", ".st-head", ".st-table tbody tr", ".rec-copy", ".rec-box", ".in-head", ".in-grid article", ".demo"]
  .flatMap(s => [...document.querySelectorAll(s)]).map(el => Number(getComputedStyle(el).opacity))"""


def run_desktop(b):
    ctx = b.new_context(viewport={"width": 1440, "height": 900})
    pg = ctx.new_page()
    errs = []
    pg.on("pageerror", lambda e: errs.append(str(e)))
    # The test reads canvas pixels back, which makes Chromium advise willReadFrequently: that is the
    # harness, not the page, so that one advisory is not counted.
    pg.on("console", lambda m: errs.append(m.text) if m.type in ("error", "warning") and "willReadFrequently" not in m.text else None)
    pg.goto(SITE + "/", wait_until="load")
    pg.wait_for_timeout(1800)
    check("desktop: smooth scroll is on for a fine pointer", pg.evaluate("document.documentElement.classList.contains('has-lenis')"))
    check("desktop: the gate became a scrubbed stage", pg.evaluate("document.getElementById('gate').classList.contains('is-scrub')"))
    r = pg.evaluate(GATE_RANGE)
    check("desktop: the gate has a scroll range of at least 600px", r and r["end"] - r["start"] >= 600, str(r))

    # a walk through every stage, in order, then the same stages reached by jumping backwards
    expected = [(0.06, 0), (0.30, 1), (0.50, 2), (0.70, 3), (0.94, 4)]
    reds, names = {}, {}
    for p, want in expected + list(reversed(expected)):
        pg.evaluate(f"window.scrollTo(0, {r['start'] + p * (r['end'] - r['start'])})")
        pg.wait_for_timeout(1100)
        s = pg.evaluate(STATE)
        reds[want] = pg.evaluate(RED)
        names[want] = s["name"]
        check(f"desktop: progress {p:.2f} shows stage {want + 1}", s["stage"] == want and s["readout"] == f"Stage {want + 1:02d} / 05", json.dumps(s))
        fit = pg.evaluate("(() => ({ list: document.getElementById('gate-steps').getBoundingClientRect().bottom, h: innerHeight }))()")
        check(f"desktop: the step list fits the screen at stage {want + 1}", fit["list"] <= fit["h"] - 8, json.dumps(fit))
    width = pg.evaluate("document.getElementById('gate-canvas').getBoundingClientRect().width")
    check("desktop: the gate scene is large enough to be the star (3x pixels)", width >= 750, f"{width:.0f}px")
    only = pg.evaluate("[...document.querySelectorAll('#gate-steps .pw')].filter(w => w.getBoundingClientRect().height > 4).length")
    check("desktop: only the active step is expanded", only == 1, str(only))
    tol = pg.evaluate("document.getElementById('g3-text').textContent")
    check("desktop: the tolerance reads as 0.0%, not +0.0%", "against a 0.0% tolerance" in tol, tol)
    check("desktop: stage names follow the story", [names[i] for i in range(5)] == ["Audit", "Case clears", "Guardrail fails", "Refused", "Signed"], str(names))
    check("desktop: the refusal only appears late in the scene", reds[4] > 400 and reds[0] < 50, f"red px by stage {reds}")
    pg.evaluate(f"window.scrollTo(0, {r['start'] + 0.5 * (r['end'] - r['start'])})")
    pg.wait_for_timeout(900)
    check("desktop: the meter tracks progress", abs(pg.evaluate(STATE)["fill"] - 0.5) < 0.08, str(pg.evaluate(STATE)["fill"]))
    check("desktop: earlier stages read as done", pg.evaluate(STATE)["done"] == 2)

    # a hard jump to the bottom must leave nothing hidden
    pg.evaluate("window.scrollTo(0, 0)")
    pg.wait_for_timeout(600)
    pg.evaluate("window.scrollTo(0, document.documentElement.scrollHeight)")
    pg.wait_for_timeout(2600)
    low = min(pg.evaluate(REVEALS))
    check("desktop: after a jump to the bottom no reveal is left hidden", low > 0.98, f"min opacity {low}")
    belt = pg.evaluate("""() => ({ fill: parseFloat(document.querySelector('.belt-fill').style.transform.match(/scaleX\\(([\\d.]+)\\)/)[1]),
      crate: parseFloat(document.querySelector('.belt-crate').style.transform.match(/translateX\\(([\\d.]+)px\\)/)[1]), w: innerWidth })""")
    check("desktop: the progress belt reaches the end", belt["fill"] > 0.98 and belt["crate"] > belt["w"] - 40, json.dumps(belt))
    word = pg.evaluate("(() => { const r = document.querySelector('.foot-big').getBoundingClientRect(); return { top: r.top, bottom: r.bottom, h: innerHeight }; })()")
    check("desktop: the footer wordmark is fully in view at the bottom", word["top"] >= 0 and word["bottom"] <= word["h"] + 2, json.dumps(word))

    # anchors clear the sticky nav, with and without the eased scroll
    for label, target in (("Evidence", "#h-evidence"), ("Record", "#h-record"), ("Install", "#h-install"), ("Gate", "#h-gate")):
        pg.evaluate("window.scrollTo(0, 0)")
        pg.wait_for_timeout(500)
        pg.click(f".nav nav a:has-text('{label}')")
        pg.wait_for_timeout(2400)
        top = pg.evaluate(f"document.querySelector('{target}').getBoundingClientRect().top")
        nav = pg.evaluate("document.querySelector('.nav').getBoundingClientRect().bottom")
        check(f"desktop: the {label} link lands its heading below the nav", nav - 1 <= top < 450, f"top={top:.0f} nav={nav:.0f}")

    # evidence lines arrive one by one and finish
    pg.evaluate("document.getElementById('evidence').scrollIntoView()")
    pg.wait_for_timeout(2200)
    lines = pg.evaluate("[...document.querySelectorAll('#ev-pre .ln')].map(l => Number(getComputedStyle(l).opacity))")
    check("desktop: the evidence renders as separate lines and they all finish visible", len(lines) >= 8 and min(lines) > 0.98, f"{len(lines)} lines, min {min(lines) if lines else None}")
    check("desktop: no console errors or warnings", not errs, "; ".join(errs[:3]))
    total = pg.evaluate("document.documentElement.scrollHeight")
    print(f"INFO desktop scrollHeight = {total}px = {total / 900:.1f} screens")
    ctx.close()


def run_reduced(b):
    ctx = b.new_context(viewport={"width": 1440, "height": 900}, reduced_motion="reduce")
    pg = ctx.new_page()
    errs = []
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.on("console", lambda m: errs.append(m.text) if m.type in ("error", "warning") else None)
    pg.goto(SITE + "/", wait_until="load")
    pg.wait_for_timeout(1500)
    check("reduced: no smooth scroll", not pg.evaluate("document.documentElement.classList.contains('has-lenis')"))
    check("reduced: the gate stays a normal section", not pg.evaluate("document.getElementById('gate').classList.contains('is-scrub')"))
    gate_h = pg.evaluate("document.getElementById('gate').getBoundingClientRect().height")
    check("reduced: the gate is a normal section, not the 190svh scrub wrapper", gate_h < 900 * 1.4, f"{gate_h:.0f}px")
    ops = pg.evaluate("[...document.querySelectorAll('#gate-steps li')].map(li => Number(getComputedStyle(li).opacity))")
    check("reduced: every step is fully readable", len(ops) == 5 and min(ops) == 1, str(ops))
    check("reduced: the canvas shows the finished refusal", pg.evaluate(RED) > 400)
    check("reduced: reveals start visible", min(pg.evaluate(REVEALS)) == 1)
    check("reduced: no console errors or warnings", not errs, "; ".join(errs[:3]))
    total = pg.evaluate("document.documentElement.scrollHeight")
    print(f"INFO reduced-motion scrollHeight = {total}px")
    ctx.close()


def run_phone(b):
    ctx = b.new_context(viewport={"width": 390, "height": 844}, device_scale_factor=2, has_touch=True, is_mobile=True)
    pg = ctx.new_page()
    errs = []
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.on("console", lambda m: errs.append(m.text) if m.type in ("error", "warning") else None)
    pg.goto(SITE + "/", wait_until="load")
    pg.wait_for_timeout(1800)
    check("phone: native scroll (no smooth-scroll library)", not pg.evaluate("document.documentElement.classList.contains('has-lenis')"))
    check("phone: the gate is still a scrubbed stage", pg.evaluate("document.getElementById('gate').classList.contains('is-scrub')"))
    r = pg.evaluate(GATE_RANGE)
    for p, want in ((0.06, 0), (0.5, 2), (0.94, 4)):
        pg.evaluate(f"window.scrollTo(0, {r['start'] + p * (r['end'] - r['start'])})")
        pg.wait_for_timeout(1100)
        check(f"phone: progress {p:.2f} shows stage {want + 1}", pg.evaluate(STATE)["stage"] == want)
    open_p = pg.evaluate("[...document.querySelectorAll('#gate-steps .pw')].filter(w => w.getBoundingClientRect().height > 4).length")
    check("phone: only the active step is expanded", open_p == 1, str(open_p))
    stage_box = pg.evaluate("(() => { const s = document.querySelector('.gate-stage').getBoundingClientRect(); const l = document.querySelector('#gate-steps').getBoundingClientRect(); return { stageBottom: s.bottom, listBottom: l.bottom, h: innerHeight }; })()")
    check("phone: the whole stage fits the screen", stage_box["listBottom"] <= stage_box["h"] + 1, json.dumps(stage_box))
    check("phone: no horizontal overflow", pg.evaluate("document.documentElement.scrollWidth <= innerWidth"))
    pg.evaluate("window.scrollTo(0, document.documentElement.scrollHeight)")
    pg.wait_for_timeout(2600)
    check("phone: after a jump to the bottom no reveal is left hidden", min(pg.evaluate(REVEALS)) > 0.98)
    check("phone: no console errors or warnings", not errs, "; ".join(errs[:3]))
    total = pg.evaluate("document.documentElement.scrollHeight")
    print(f"INFO phone scrollHeight = {total}px = {total / 844:.1f} screens")
    ctx.close()


SIZES = [("phone", 390, 844, 2), ("netbook", 1366, 768, 1), ("laptop", 1440, 900, 1), ("fhd", 1920, 1080, 1), ("qhd", 2560, 1440, 1), ("uhd", 3840, 2160, 1)]
PPI = """() => { const q = (s) => document.querySelector(s), r = (el) => el.getBoundingClientRect();
  return { root: parseFloat(getComputedStyle(document.documentElement).fontSize), body: parseFloat(getComputedStyle(document.body).fontSize),
    nav: r(q('.nav')).height, h1: r(q('.h1-word')).height, rail: r(q('.rail')).bottom, overflowX: document.documentElement.scrollWidth > innerWidth,
    btn: Math.min(...[...document.querySelectorAll('.btn')].filter(b => b.offsetParent).map(b => r(b).height)),
    hero: r(q('.hero')).bottom, h: innerHeight, w: innerWidth, canvas: r(q('#hero-line')).width }; }"""


def run_ppi(b):
    """PPI scaling: one root size drives the UI, so type, nav and title grow with the display and the layout holds."""
    seen = {}
    for name, w, h, dpr in SIZES:
        ctx = b.new_context(viewport={"width": w, "height": h}, device_scale_factor=dpr, has_touch=(name == "phone"), is_mobile=(name == "phone"))
        pg = ctx.new_page()
        pg.goto(SITE + "/", wait_until="load")
        pg.wait_for_timeout(2600)
        m = pg.evaluate(PPI)
        seen[name] = m
        check(f"ppi {name} {w}x{h}: no horizontal overflow", not m["overflowX"])
        check(f"ppi {name}: body text is at least 14px", m["body"] >= 14, f"{m['body']}px")
        check(f"ppi {name}: buttons are at least 44px tall", m["btn"] >= 43.5, f"{m['btn']}px")
        if name != "phone":
            check(f"ppi {name}: the hero's readout rail fits the fold", m["rail"] <= m["h"], f"rail bottom {m['rail']:.0f} of {m['h']}")
        print(f"INFO ppi {name}: root {m['root']:.1f}px body {m['body']:.1f}px nav {m['nav']:.0f}px title {m['h1']:.0f}px rail bottom {m['rail']:.0f}/{m['h']}")
        ctx.close()
    order = [seen[n]["root"] for n in ("phone", "netbook", "laptop", "fhd", "qhd", "uhd")]
    check("ppi: the root size never shrinks as the display grows", order == sorted(order), str(order))
    check("ppi: a phone root is 15px, a laptop 16px and a 4K display at least 24px", seen["phone"]["root"] == 15 and seen["laptop"]["root"] == 16 and seen["uhd"]["root"] >= 24)
    check("ppi: the nav is at least 1.5x taller on 4K than on a laptop", seen["uhd"]["nav"] >= seen["laptop"]["nav"] * 1.5, f"{seen['uhd']['nav']:.0f} vs {seen['laptop']['nav']:.0f}")
    check("ppi: the title is at least 1.4x taller on 4K than on a laptop", seen["uhd"]["h1"] >= seen["laptop"]["h1"] * 1.4, f"{seen['uhd']['h1']:.0f} vs {seen['laptop']['h1']:.0f}")
    check("ppi: on 4K the hero fills its screen (the next section starts at the fold)", abs(seen["uhd"]["hero"] - seen["uhd"]["h"]) <= 6, f"hero bottom {seen['uhd']['hero']:.0f} of {seen['uhd']['h']}")


with sync_playwright() as p:
    try:
        b = p.chromium.launch(args=["--use-angle=swiftshader", "--enable-unsafe-swiftshader"])
    except Exception:
        b = p.chromium.launch(executable_path=exe(), args=["--use-angle=swiftshader", "--enable-unsafe-swiftshader"])
    run_desktop(b)
    run_reduced(b)
    run_phone(b)
    run_ppi(b)
    b.close()

failed = [r for r in results if not r[1]]
print(f"\n{len(results) - len(failed)}/{len(results)} passed")
sys.exit(1 if failed else 0)
