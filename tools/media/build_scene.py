#!/usr/bin/env python3
"""Build the self-contained scenes that klieg (or any frame-seeking renderer) turns into media.

  python3 tools/media/build_scene.py OUT_DIR

Writes OUT_DIR/og-scene.html (1200x630 card) and OUT_DIR/loop-scene.html (960x400 hero loop).
Both inline docs/assets/pixel.js with its `export` keywords removed, because a page opened
from file:// cannot import ES modules. Fonts are referenced by absolute file URI from
docs/assets/fonts. Each scene exposes a paused GSAP timeline as window.__tl, which is the
contract scripts/motion_render.py in hermes-klieg seeks.

Render (needs python with playwright):
  python scripts/motion_render.py OUT_DIR/og-scene.html og.png --preview 7.6 --width 1200 --height 630
  python scripts/motion_render.py OUT_DIR/loop-scene.html loop.gif --fps 12 --duration 11.59 --width 960 --height 400 --format gif
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
ASSETS = ROOT / "docs" / "assets"
GSAP = (ASSETS / "vendor" / "gsap.min.js").read_text()
PIXEL = re.sub(r"^export ", "", (ASSETS / "pixel.js").read_text(), flags=re.M)
FONTS = (ASSETS / "fonts").as_uri()

CSS = f"""
@font-face {{ font-family: "Anton"; src: url("{FONTS}/anton.woff2") format("woff2"); }}
@font-face {{ font-family: "Silkscreen"; src: url("{FONTS}/silkscreen-400.woff2") format("woff2"); }}
@font-face {{ font-family: "JetBrains Mono"; src: url("{FONTS}/jetbrains-mono-latin.woff2") format("woff2"); font-weight: 100 800; }}
* {{ box-sizing: border-box; margin: 0; }}
html, body {{ background: #0b1020; color: #efe7d2; overflow: hidden; }}
canvas {{ display: block; image-rendering: pixelated; }}
"""

OG = f"""<!doctype html><html><head><meta charset="utf-8"><style>{CSS}
body {{ width: 1200px; height: 630px; position: relative; }}
.frame {{ position: absolute; inset: 14px; border: 1px solid #2a3558; }}
.kick {{ position: absolute; left: 56px; top: 44px; font: 400 20px/1 "Silkscreen"; letter-spacing: .08em; text-transform: uppercase; color: #b9bfd2; }}
h1 {{ position: absolute; left: 52px; top: 82px; font: 400 138px/.9 "Anton"; text-transform: uppercase; }}
h1 i {{ color: #ff5a36; font-style: normal; }}
.sub {{ position: absolute; left: 56px; top: 218px; width: 620px; font: 500 20px/1.4 "JetBrains Mono"; color: #b9bfd2; z-index: 2; }}
.sub b {{ color: #efe7d2; font-weight: 700; }}
#scene {{ position: absolute; left: 240px; top: 288px; width: 900px; }}
.tag {{ position: absolute; right: 56px; top: 46px; font: 400 17px/1 "Silkscreen"; letter-spacing: .08em; text-transform: uppercase; color: #b9bfd2; }}
</style></head><body>
<div class="frame"></div>
<div class="kick">Toggle Wars / Track 03</div>
<h1>Docket<i>.</i></h1>
<p class="sub">A release is not allowed to proceed until <b>every case clears</b>. The decision is signed.</p>
<div class="tag">langersword.github.io/docket</div>
<canvas id="scene"></canvas>
<script>{GSAP}</script>
<script>{PIXEL}
const canvas = document.getElementById("scene");
const line = new ReleaseLine(canvas, {{ reduced: true }});
const proxy = {{ t: line.loopStatic }};
window.__tl = gsap.timeline({{ paused: true }});
window.__tl.to(proxy, {{ t: line.loopStatic, duration: 1, ease: "none", onUpdate: () => line.draw(proxy.t) }});
line.draw(proxy.t);
</script></body></html>
"""

LOOP = f"""<!doctype html><html><head><meta charset="utf-8"><style>{CSS}
body {{ width: 960px; height: 400px; position: relative; }}
#scene {{ position: absolute; left: 0; top: 0; width: 960px; }}
.cap {{ position: absolute; left: 20px; bottom: 16px; right: 20px; font: 400 14px/1 "Silkscreen"; letter-spacing: .08em; text-transform: uppercase; color: #939cba; display: flex; justify-content: space-between; }}
.cap b {{ color: #efe7d2; font-weight: 400; }}
</style></head><body>
<canvas id="scene"></canvas>
<div class="cap"><span><b>docket.</b> release line</span><span>one refused case blocks the release</span></div>
<script>{GSAP}</script>
<script>{PIXEL}
const canvas = document.getElementById("scene");
const line = new ReleaseLine(canvas, {{ reduced: true }});
const proxy = {{ t: 0 }};
window.__tl = gsap.timeline({{ paused: true }});
window.__tl.to(proxy, {{ t: line.loop - 0.001, duration: line.loop - 0.001, ease: "none", onUpdate: () => line.draw(proxy.t) }});
line.draw(0);
window.__loopSeconds = line.loop;
</script></body></html>
"""

if __name__ == "__main__":
    out = Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    (out / "og-scene.html").write_text(OG)
    (out / "loop-scene.html").write_text(LOOP)
    print("wrote", out / "og-scene.html", "and", out / "loop-scene.html")
