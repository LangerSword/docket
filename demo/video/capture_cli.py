#!/usr/bin/env python3
"""Run the real docket commands against the live self-hosted Flagsmith and save their real output.

Each scenario runs in its own directory holding that experiment's docket.toml, so the command that
runs is exactly the command the film shows (`docket gate`). Output goes to demo/video/captures.json,
which the film replays. Tokens never appear in any command's output; this also scans for them.
"""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
RUN = ROOT / "demo" / "groundtruth-runs" / "20261129-110020"
OUT = Path(__file__).resolve().parent / "captures.json"
PY = str(ROOT / ".venv" / "bin" / "python")

env = dict(os.environ)
for line in (ROOT / "deploy" / "flagsmith" / ".env").read_text().splitlines():
    if "=" in line and not line.startswith("#"):
        k, v = line.split("=", 1)
        env[k] = v
env["DOCKET_EMAIL"], env["DOCKET_PASSWORD"] = env["FLAGSMITH_ADMIN_EMAIL"], env["FLAGSMITH_ADMIN_PASSWORD"]
env["DOCKET_SIGNING_KEY"] = (RUN / "signing.key").read_text().strip()
env["PYTHONPATH"] = str(ROOT)
secrets = [env["DOCKET_PASSWORD"], env["DOCKET_SIGNING_KEY"], env.get("POSTGRES_PASSWORD", "x" * 40)]

VIDEO = ROOT / "demo" / "groundtruth-runs" / "video-final" / "reserved" / "docket.toml"

# Refresh the results of the unshipped winner (read-only on the experiment; Flagsmith throttles it to 1 per 5 min)
# so its audit has no stale-results warning. Nothing about the experiment changes.
sys.path.insert(0, str(ROOT))
import tomllib  # noqa: E402
from docket.client import Flagsmith  # noqa: E402

_video = tomllib.loads(VIDEO.read_text())
try:
    _client = Flagsmith.login("http://localhost:8100", env["DOCKET_EMAIL"], env["DOCKET_PASSWORD"])
    _client.refresh_results(_video["flagsmith"]["environment"], _video["experiment"]["id"])
    import time as _t; _t.sleep(3)
except Exception as exc:  # a throttled refresh is fine; the audit will say how old the results are
    print("refresh skipped:", exc)

# name -> (config file, shown command, argv)
SCENARIOS = {
    "gate_guardrail": ("docket.guardrail.toml", "docket gate", ["gate"]),
    "gate_aa": ("docket.aa.toml", "docket gate", ["gate"]),
    "gate_lift": (VIDEO, "docket gate", ["gate"]),
    "gate_losing": ("docket.losing.toml", "docket gate", ["gate"]),
    "gate_srm": ("docket.srm.toml", "docket gate", ["gate"]),
    "audit_keyless": ("docket.keyless.toml", "docket audit --events-url http://localhost:8100/api/",
                      ["audit", "--events-url", "http://localhost:8100/api/"]),
    "audit_typo": ("docket.typo.toml", "docket audit --events-url http://localhost:8100/api/",
                   ["audit", "--events-url", "http://localhost:8100/api/"]),
    "audit_cloud": (VIDEO, "docket audit --events-url https://events.api.flagsmith.com/",
                    ["audit", "--events-url", "https://events.api.flagsmith.com/"]),
    "audit_clean": (VIDEO, "docket audit --events-url http://localhost:8100/api/",
                    ["audit", "--events-url", "http://localhost:8100/api/"]),
    "release_check": ("release.aa-lift-guardrail.toml", "docket release check", ["release", "check"]),
    "release_ship_refused": ("release.aa-lift-guardrail.toml", "docket release ship --confirm",
                             ["release", "ship", "--confirm"]),
}

captures: dict[str, dict] = {}
for name, (config, shown, argv) in SCENARIOS.items():
    work = Path(tempfile.mkdtemp(prefix="cap-"))
    shutil.copy(config if isinstance(config, Path) else RUN / "configs" / config, work / "docket.toml")
    result = subprocess.run([PY, "-m", "docket.cli", *argv], cwd=work, env=env, capture_output=True, text=True, timeout=120)
    out = (result.stdout + result.stderr).rstrip("\n")
    for s in secrets:
        if s and s in out:
            sys.exit(f"{name}: a secret appears in the output, refusing to save it")
    out = out.replace(str(work), ".").replace(str(Path.home()), "~")
    captures[name] = {"cmd": shown, "exit": result.returncode, "out": out}
    print(f"{name:22s} exit {result.returncode:>2}  {out.splitlines()[0][:70] if out else '(empty)'}")
    shutil.rmtree(work, ignore_errors=True)

# a signed record verifies, and a tampered copy does not
rec = RUN / "verified-ship" / "record.json"
if not rec.exists():
    rec = RUN / "record.json"
work = Path(tempfile.mkdtemp(prefix="cap-"))
good, bad = work / "record.json", work / "tampered.json"
shutil.copy(rec, good)
text = rec.read_text()
data = json.loads(text)


def edit(o):
    """Change one number in the verdict, the way an attacker would."""
    if isinstance(o, dict):
        for k, v in o.items():
            if k == "lift" and isinstance(v, (int, float)):
                o[k] = v + 0.01
                return True
            if edit(v):
                return True
    elif isinstance(o, list):
        for v in o:
            if edit(v):
                return True
    return False


assert edit(data), "no lift to edit in the record"
bad.write_text(json.dumps(data, indent=2))
for name, f in (("verify_ok", good), ("verify_tampered", bad)):
    result = subprocess.run([PY, "-m", "docket.cli", "verify", f.name], cwd=work, env=env, capture_output=True, text=True)
    out = (result.stdout + result.stderr).rstrip("\n")
    captures[name] = {"cmd": f"docket verify {'record.json' if f is good else 'tampered.json'}", "exit": result.returncode, "out": out}
    print(f"{name:22s} exit {result.returncode:>2}  {out.splitlines()[0][:70] if out else '(empty)'}")

OUT.write_text(json.dumps(captures, indent=2))
print("wrote", OUT)
