#!/usr/bin/env python3
"""Ship one real winner and prove, from the real Flagsmith SDK, that real users now get it.

    ~/gt-venv/bin/python demo/verify_real_ship.py --config path/to/docket.toml [--ship]

Without --ship it only audits, gates and samples what users are served now. With --ship it then runs
`docket ship --confirm --sign`, verifies the signed record, and samples again until every fresh
identity is served the winner (or it gives up). Flagsmith's own REST API saying "completed, 100%"
is not enough and was once wrong: the experiment's rollout kept serving both arms.

Needs the Flagsmith SDK, which Docket itself does not (use a venv outside the repo):
    uv venv ~/gt-venv && uv pip install --python ~/gt-venv/bin/python flagsmith==6.7.0
Credentials: DOCKET_EMAIL / DOCKET_PASSWORD (or DOCKET_TOKEN). Signing: DOCKET_SIGNING_KEY.
Nothing secret is printed. Exit 0 only when every user is served the winner and the record verifies.
"""
from __future__ import annotations

import argparse
import collections
import json
import os
import subprocess
import sys
import tempfile
import time
import tomllib
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT))

from docket.client import Flagsmith as Rest  # noqa: E402


def docket(*args: str, config: Path) -> subprocess.CompletedProcess:
    return subprocess.run([sys.executable, "-m", "docket.cli", "--config", str(config), *args],
                          capture_output=True, text=True, cwd=ROOT, env=os.environ.copy())


def served(sdk, feature: str, n: int) -> dict[str, int]:
    """What `n` brand-new identities are served right now, as {value: count}."""
    counts: collections.Counter[str] = collections.Counter()
    for _ in range(n):
        flag = sdk.get_identity_flags(identifier=f"verify-{uuid.uuid4().hex}").get_flag(feature)
        counts[f"{flag.value}"] += 1
    return dict(counts)


def say(step: str, detail: object = "") -> None:
    print(f"[{time.strftime('%H:%M:%S')}] {step}" + (f": {detail}" if detail != "" else ""), flush=True)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--config", required=True, type=Path, help="docket.toml of the experiment")
    parser.add_argument("--ship", action="store_true", help="actually ship (default: look, do not touch)")
    parser.add_argument("--identities", type=int, default=100)
    parser.add_argument("--wait", type=int, default=90, help="seconds to wait for users to be served the winner")
    args = parser.parse_args()

    raw = tomllib.loads(args.config.read_text())
    base = raw["flagsmith"]["base"].rstrip("/")
    env = raw["flagsmith"]["environment"]
    xid = int(raw["experiment"]["id"]) if "experiment" in raw and "id" in raw["experiment"] \
        else int(raw["experiment"][0]["id"])
    try:
        from flagsmith import Flagsmith as Sdk
    except ImportError:
        print("the Flagsmith SDK is not installed here; see the top of this file", file=sys.stderr)
        return 2

    token = os.environ.get("DOCKET_TOKEN")
    rest = Rest(base=base, token=token) if token else Rest.login(
        base, os.environ["DOCKET_EMAIL"], os.environ["DOCKET_PASSWORD"])
    exp = rest.experiment(env, xid)
    feature = exp["feature"]["name"]
    say("experiment", f"#{xid} on feature {feature!r}, status {exp.get('status')}")

    audit = docket("audit", config=args.config)
    say("audit exit", audit.returncode)
    gate = docket("gate", config=args.config)
    first = (gate.stdout.strip().splitlines() or ["(no output)"])[0]
    say("gate", f"{first}  (exit {gate.returncode})")
    if gate.returncode != 0:
        print("not a winner, nothing to ship", file=sys.stderr)
        return 1

    sdk = Sdk(environment_key=env, api_url=base + "/api/v1")
    before = served(sdk, feature, args.identities)
    say("users are served, before", before)
    if not args.ship:
        say("dry run", "pass --ship to ship it")
        return 0

    workdir = Path(tempfile.mkdtemp(prefix="docket-verify-"))
    record, ledger = workdir / "record.json", workdir / "ledger.jsonl"
    ship = docket("ship", "--confirm", "--sign", "--record", str(record), "--ledger", str(ledger), config=args.config)
    say("ship exit", ship.returncode)
    print(ship.stdout.strip() or ship.stderr.strip())
    if ship.returncode != 0:
        return 1
    winner = json.loads(record.read_text())["mutation"]["value"]
    verify = docket("verify", str(record), config=args.config)
    say("verify the signed record", f"exit {verify.returncode}")

    deadline, after = time.time() + args.wait, {}
    while True:
        after = served(sdk, feature, args.identities)
        say("users are served, after", after)
        if set(after) == {winner} or time.time() > deadline:
            break
        time.sleep(5)
    sdk.close()

    final = rest.experiment(env, xid)
    ok = set(after) == {winner} and verify.returncode == 0 and final.get("status") == "completed"
    say("flagsmith says the experiment is", final.get("status"))
    say("RESULT", "PASS: every fresh user is served the winner and the record verifies" if ok else "FAIL")
    say("record", record)
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
