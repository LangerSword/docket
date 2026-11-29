#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
FLAGSMITH=${FLAGSMITH_BIN:-flagsmith}
EVIDENCE="$ROOT/witness"
mkdir -p "$EVIDENCE"

need() {
  command -v "$1" >/dev/null 2>&1 || {
    printf 'toggle-witness: missing %s\n' "$1" >&2
    exit 2
  }
}

need "$FLAGSMITH"
need jq

flag=${1:?usage: preflight.sh <flag>}
snapshot="$EVIDENCE/${flag}-snapshot.json"

"$FLAGSMITH" flag get "$flag" --json > "$snapshot"

segments=$(jq '.segment_overrides // 0' "$snapshot")
if [ "$segments" -ne 0 ]; then
  printf 'toggle-witness: %s has %s segment override(s); witness the default only on a clean flag\n' "$flag" "$segments" >&2
  exit 3
fi

variants=$(jq '.variants // [] | length' "$snapshot")
if [ "$variants" -ne 1 ]; then
  printf 'toggle-witness: %s has %s variants; this skill expects one variant plus the control value\n' "$flag" "$variants" >&2
  exit 3
fi

jq -r --arg flag "$flag" --arg path "$snapshot" \
  '"\($flag)  value=\(.value)  variant=\(if (.variants[0].key // "") == "" then .variants[0].id else .variants[0].key end)  weight=\(.variants[0].weight)%  snapshot=\($path)"' \
  "$snapshot"