#!/usr/bin/env python3
"""Gather every number and byte the film shows into demo/video/data.js. Nothing is typed by hand here.

Reads: captures.json (real docket commands), ship/before.json + after.json (real SDK samples), the
ground-truth run's results JSON, and runs two more real commands: `docker ps` for the Flagsmith stack and a
real install of the locally built release. Fails loudly when something the film claims is missing.
"""
from __future__ import annotations

import http.server
import json
import os
import re
import subprocess
import sys
import tempfile
import threading
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
RUN = ROOT / "demo" / "groundtruth-runs" / "20261129-110020"

cap = json.loads((HERE / "captures.json").read_text())
before = json.loads((HERE / "ship" / "before.json").read_text())
after = json.loads((HERE / "ship" / "after.json").read_text())

if after.get("status") != "completed" or set(after["served"]) != {"bold-cta-v2"}:
    sys.exit("the ship scene did not end with every user on the winner; re-record it")

# --- the dashboard numbers (chapter 1) come from the real guardrail gate output
gate = cap["gate_guardrail"]["out"]
m = re.search(r"lift ([+-][\d.]+)%.*chance to win ([\d.]+)%", gate)
refund = re.search(r"refund_requested moved the wrong way: \[([+-][\d.]+)%, ([+-][\d.]+)%\]", gate)
if not (m and refund):
    sys.exit("could not read the lift and the refund interval from the guardrail gate output")
# --- refund rates of the guardrail experiment, observed in its own results (chapter 2)
_g = json.loads((RUN / "evidence" / "results-guardrail.json").read_text())
_pg = (_g.get("results") or _g)["payload"]
_refund = next(r for r in _pg["metrics"] if r["metric_id"] == 2)["variants"]
_rate = {k: _refund[k]["sum"] / _refund[k]["n"] * 100 for k in _refund}
_treat = next(k for k in _rate if k != "control")
dash = {"refund_control": round(_rate["control"], 1), "refund_treat": round(_rate[_treat], 1),
        "refund_x": round(_rate[_treat] / _rate["control"], 1),
        "lift": m.group(1) + "%", "chance": m.group(2) + "%", "refund_lo": refund.group(1) + "%", "refund_hi": refund.group(2) + "%"}

# --- the raw Flagsmith results row for the guardrail experiment (chapter 4)
res = json.loads((RUN / "evidence" / "results-guardrail.json").read_text())
payload = (res.get("results") or res)["payload"]
row = payload["metrics"][0]
treat_key = next(k for k in row["inference"] if k != "control")
raw_inf = row["inference"][treat_key]
results_row = {"metric_id": row["metric_id"], "inference": {treat_key: {k: raw_inf[k] for k in ("lift", "ci_low", "ci_high", "chance_to_win")}}}

# --- the real stack (chapter 9)
ps = subprocess.run(["docker", "ps", "--filter", "name=docket-flagsmith-", "--format", "{{.Names}}\t{{.Status}}\t{{.Image}}"],
                    capture_output=True, text=True, check=True).stdout.strip().splitlines()
containers = [dict(zip(("name", "status", "image"), line.split("\t"))) for line in ps if "test" not in line]
ver = subprocess.run(["curl", "-s", "-m", "5", "http://localhost:8100/version/"], capture_output=True, text=True).stdout
version = json.loads(ver) if ver.startswith("{") else {}

# --- a real install of the real local build (chapter 26)
dist = ROOT / "dist" / "release"
if not (dist / "SHA256SUMS").exists():
    sys.exit("run `python3 scripts/release.py build` first")
handler = lambda *a, **k: http.server.SimpleHTTPRequestHandler(*a, directory=str(dist), **k)  # noqa: E731
http.server.SimpleHTTPRequestHandler.log_message = lambda *a, **k: None
httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
threading.Thread(target=httpd.serve_forever, daemon=True).start()
prefix = Path(tempfile.mkdtemp(prefix="film-install-"))
version_file = (ROOT / "VERSION").read_text().strip()
inst = subprocess.run(["sh", str(ROOT / "install.sh"), "--components", "cli,tui,desktop", "--version", version_file,
                       "--base-url", f"http://127.0.0.1:{httpd.server_address[1]}", "--prefix", str(prefix)],
                      capture_output=True, text=True, env=dict(os.environ, HOME=str(prefix)))
httpd.shutdown()
if inst.returncode != 0:
    sys.exit("install failed: " + inst.stderr)
install_out = "\n".join(l for l in inst.stdout.splitlines() if l.strip() and "not on your PATH" not in l and "export PATH" not in l and "fish_add_path" not in l and "Add it" not in l)
install_out = install_out.replace(str(prefix), "~/.local")

data = {
    "captures": cap, "dash": dash, "results_row": results_row,
    "before": before["served"], "after": after["served"], "users": sum(before["served"].values()),
    "containers": containers, "flagsmith_version": version, "install": {"cmd": "curl -fsSL .../install.sh | sh -s -- --components cli,tui,desktop", "out": install_out},
    "version": version_file,
}
(HERE / "data.js").write_text("window.DATA = " + json.dumps(data, indent=1) + ";\n")
print("data.js written:", {k: (len(v) if hasattr(v, '__len__') else v) for k, v in data.items() if k in ('containers', 'users', 'version')},
      "| dash", dash, "| before", before["served"], "| after", after["served"])
