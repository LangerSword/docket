#!/usr/bin/env python3
"""Record the real TUI shipping the real winner, and sample real users before and after.

Needs the Flagsmith SDK (run with the venv from demo/groundtruth.py). Everything on screen is the product
running: a real Docket API, the real docket-tui, a real self-hosted Flagsmith, and a ship that cannot be
repeated (it completes the experiment). Output: demo/video/ship/{tui.mp4,before.json,after.json}.
"""
from __future__ import annotations

import collections
import json
import os
import subprocess
import sys
import time
import tomllib
import urllib.request
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = Path(__file__).resolve().parent / "ship"
OUT.mkdir(exist_ok=True)
RESERVED = ROOT / "demo" / "groundtruth-runs" / "video-final" / "reserved"
PORT = 8791

env = dict(os.environ)
for line in (ROOT / "deploy" / "flagsmith" / ".env").read_text().splitlines():
    if "=" in line and not line.startswith("#"):
        k, v = line.split("=", 1)
        env[k] = v
sys.path.insert(0, str(ROOT))
from docket.client import Flagsmith as Rest  # noqa: E402
from flagsmith import Flagsmith as Sdk  # noqa: E402

# The experiment is called what a user would call it, not the harness label "reserved, never shipped", which
# would read wrong on screen after the ship.
_rel = RESERVED / "docket.release.toml"
_txt = _rel.read_text()
_txt = _txt.replace('label = "Second real lift (reserved, never shipped)"', 'label = "Checkout CTA copy"')
_txt = __import__("re").sub(r'name = "gt-[^"]*-reserved"', 'name = "checkout-cta-release"', _txt)
_rel.write_text(_txt)
cfg = tomllib.loads(_txt)
ek, xid = cfg["flagsmith"]["environment"], cfg["experiment"][0]["id"]
rest = Rest.login("http://localhost:8100", env["FLAGSMITH_ADMIN_EMAIL"], env["FLAGSMITH_ADMIN_PASSWORD"])
status = rest.experiment(ek, xid)["status"]
if status != "running":
    sys.exit(f"experiment {xid} is {status}, not running: it is already shipped, generate a fresh winner")
feature = rest.experiment(ek, xid)["feature"]["name"]
sdk = Sdk(environment_key=ek, api_url="http://localhost:8100/api/v1")


def users(n: int = 200) -> dict[str, int]:
    return dict(collections.Counter(
        sdk.get_identity_flags(identifier="film-" + uuid.uuid4().hex).get_flag(feature).value for _ in range(n)))


before = users()
(OUT / "before.json").write_text(json.dumps({"experiment": xid, "feature": feature, "served": before}, indent=1))
print("before:", before)

api_env = dict(env, DOCKET_ALLOW_PRIVATE_TARGETS="1")
api = subprocess.Popen([str(ROOT / ".venv/bin/python"), "-m", "uvicorn", "server.app:app", "--port", str(PORT)],
                       cwd=ROOT, env=api_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
for _ in range(40):
    try:
        urllib.request.urlopen(f"http://127.0.0.1:{PORT}/api/v1/health", timeout=1)
        break
    except Exception:
        time.sleep(0.5)

home = Path("/tmp/film-home")
home.mkdir(exist_ok=True)
tui_env = dict(
    os.environ, PATH=f"{ROOT / 'build'}:{os.environ['PATH']}", XDG_CONFIG_HOME=str(home / "c"),
    XDG_DATA_HOME=str(home / "d"), DOCKET_API=f"http://127.0.0.1:{PORT}", DOCKET_BASE="http://localhost:8100",
    DOCKET_ENV=ek, DOCKET_TOKEN=rest.token, DOCKET_CONFIG=str(RESERVED / "docket.release.toml"),
    DOCKET_SIGNING_KEY=env.get("DOCKET_SIGNING_KEY") or os.urandom(24).hex(), COLORFGBG="15;0", COLORTERM="truecolor")

tape = f'''Output "tui.mp4"
Set Shell "bash"
Set FontSize 14
Set Width 1700
Set Height 940
Set Padding 10
Set TypingSpeed 60ms
Set Theme "Dracula"
Hide
Type "clear && cd {ROOT}/demo/video/ship && PS1='$ '" Enter
Sleep 600ms
Show
Sleep 800ms
Type "docket-tui" Enter
Sleep 5s
Type "n"
Sleep 1500ms
Enter
Sleep 1200ms
Enter
Sleep 1200ms
Enter
Sleep 7s
Tab
Sleep 2500ms
Tab
Sleep 1500ms
Type "s"
Sleep 3500ms
Type "SHIP"
Sleep 2000ms
Enter
Sleep 9s
Type "2"
Sleep 3500ms
Type "1"
Sleep 3s
Type "q"
Sleep 800ms
'''
(OUT / "tui.tape").write_text(tape)
print("recording the TUI (about 60 s)...")
result = subprocess.run(["vhs", "tui.tape"], cwd=OUT, env=tui_env, capture_output=True, text=True, timeout=240)
(OUT / "vhs.log").write_text(result.stdout + result.stderr)
time.sleep(2)
after = users()
(OUT / "after.json").write_text(json.dumps({"experiment": xid, "feature": feature, "served": after,
                                            "status": rest.experiment(ek, xid)["status"]}, indent=1))
print("after:", after, "| experiment:", rest.experiment(ek, xid)["status"], "| vhs exit", result.returncode)
api.terminate()
sdk.close()
