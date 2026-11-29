#!/usr/bin/env bash
# Open the desktop app on the live Docket demo stack, already running a real check.
#
#   desktop-native/scripts/demo.sh [release.toml]
#
# Needs the demo stack up (docker compose up -d, python demo/seed.py). It will:
#   1. start the Docket API in private-target mode if it is not already running,
#   2. log in to the demo Flagsmith with the documented demo admin account,
#   3. write an isolated profile (nothing in your real profile is touched),
#   4. launch the app with a live check already in flight.
# The token reaches the app only through its environment. Shipping is still your click.
set -euo pipefail

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
CONFIG=${1:-$ROOT/demo/docket.release.toml}
FLAGSMITH=${DEMO_FLAGSMITH:-http://localhost:8000}
API=${DOCKET_API:-http://127.0.0.1:8765}
EMAIL=${DEMO_EMAIL:-admin@demo.local}
PASSWORD=${DEMO_PASSWORD:-demo-password}
HOME_DIR=${DOCKET_DESKTOP_HOME:-$HOME/.cache/docket-desktop-demo}

[ -f "$CONFIG" ] || { echo "no release config at $CONFIG" >&2; exit 1; }
curl -sf -m 5 "$FLAGSMITH/health" >/dev/null || {
  echo "Flagsmith is not reachable at $FLAGSMITH. Start it: docker compose up -d && python demo/seed.py" >&2
  exit 1
}

if ! curl -sf -m 3 "$API/api/v1/health" >/dev/null; then
  echo "starting the Docket API on $API (private targets allowed, for the local Flagsmith)"
  (cd "$ROOT" && DOCKET_ALLOW_PRIVATE_TARGETS=1 DOCKET_RATE_LIMIT_PER_MINUTE=600 \
    nohup .venv/bin/python -m uvicorn server.app:app --host 127.0.0.1 --port "${API##*:}" \
    >"${TMPDIR:-/tmp}/docket-api.log" 2>&1 &)
  for _ in $(seq 1 40); do
    curl -sf -m 2 "$API/api/v1/health" >/dev/null && break
    sleep 0.5
  done
  curl -sf -m 2 "$API/api/v1/health" >/dev/null || { echo "the Docket API did not start" >&2; exit 1; }
  echo "(stop it later with: pkill -f 'uvicorn server.app')"
fi

TOKEN=$(curl -sf -m 10 -X POST "$FLAGSMITH/api/v1/auth/login/" \
  -H 'content-type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["key"])') || {
  echo "could not log in to $FLAGSMITH as $EMAIL" >&2
  exit 1
}

mkdir -p "$HOME_DIR"
python3 - "$CONFIG" "$HOME_DIR/profile.json" "$FLAGSMITH" "$API" <<'PY'
import json, sys, tomllib
config_path, out, flagsmith, api = sys.argv[1:5]
text = open(config_path).read()
hints = tomllib.loads(text).get("flagsmith", {})
if not hints.get("environment"):
    sys.exit(f"{config_path} has no [flagsmith] environment")
profile = {
    "api_base": api,
    "flagsmith_base": hints.get("base", flagsmith),
    "environment": hints["environment"],
    "actor": "demo",
    "events_url": "",
    "config": text,
    "theme": "dark",
    "ui_scale": 1.0,
}
json.dump(profile, open(out, "w"), indent=2)
PY

# Always build: it is a no-op when current, and a stale binary would miss newer features.
cargo build --release --quiet --manifest-path "$ROOT/desktop-native/Cargo.toml"
BIN="$ROOT/desktop-native/target/release/docket-desktop"

export DOCKET_DESKTOP_HOME="$HOME_DIR"
export DOCKET_DEV_TOKEN="$TOKEN"
export DOCKET_DEV_SIGNING_KEY=${DEMO_SIGNING_KEY:-docket-demo-signing-key}
export DOCKET_AUTOCHECK=1
exec "$BIN"
