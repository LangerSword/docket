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

flag=${1:?usage: rollback.sh <flag>}
snapshot="$EVIDENCE/${flag}-snapshot.json"
[ -f "$snapshot" ] || {
  printf 'toggle-witness: no snapshot for %s\n' "$flag" >&2
  exit 2
}
variant=$(jq -r '.variants[0].key // .variants[0].id // empty' "$snapshot")
weight=$(jq -r '.variants[0].weight // 0' "$snapshot")
[ -n "$variant" ] || { printf 'toggle-witness: no variant in snapshot\n' >&2; exit 2; }

"$FLAGSMITH" --yes flag update "$flag" --weight "${variant}=${weight}" >/dev/null
printf 'rolled back  %s  variant=%s  weight=%s%%\n' "$flag" "$variant" "$weight"