#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
FLAGSMITH=${FLAGSMITH_BIN:-flagsmith}
EVIDENCE="$ROOT/witness"

need() {
  command -v "$1" >/dev/null 2>&1 || {
    printf 'toggle-witness: missing %s\n' "$1" >&2
    exit 2
  }
}

need "$FLAGSMITH"
need jq

flag=${1:?usage: apply.sh <flag> <percent>}
percent=${2:?usage: apply.sh <flag> <percent>}
case "$percent" in
  ''|*[!0-9]*) printf 'toggle-witness: percent must be an integer\n' >&2; exit 2 ;;
esac
[ "$percent" -ge 0 ] && [ "$percent" -le 100 ] || {
  printf 'toggle-witness: percent must be 0..100\n' >&2
  exit 2
}

snapshot="$EVIDENCE/${flag}-snapshot.json"
[ -f "$snapshot" ] || {
  printf 'toggle-witness: run preflight.sh %s first\n' "$flag" >&2
  exit 2
}
variant=$(jq -r '.variants[0].key // .variants[0].id // empty' "$snapshot")
[ -n "$variant" ] || { printf 'toggle-witness: no variant in snapshot\n' >&2; exit 2; }

approval=${TW_APPROVE:-}
expected="${flag}=${percent}"
[ "$approval" = "$expected" ] || {
  printf 'toggle-witness: approval token mismatch. expected TW_APPROVE=%s\n' "$expected" >&2
  exit 5
}

"$FLAGSMITH" --yes flag update "$flag" --weight "${variant}=${percent}" >/dev/null
printf '%s  requested=%s%%  variant=%s  approval=%s\n' "$flag" "$percent" "$variant" "$approval"