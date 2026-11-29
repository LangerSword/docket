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

flag=${1:?usage: witness.sh <flag> [samples]}
samples=${2:-40}
case "$samples" in
  ''|*[!0-9]*) printf 'toggle-witness: samples must be a number\n' >&2; exit 2 ;;
esac
[ "$samples" -ge 1 ] && [ "$samples" -le 200 ] || {
  printf 'toggle-witness: samples must be 1..200\n' >&2
  exit 2
}

state=$("$FLAGSMITH" flag get "$flag" --json)
variant=$(printf '%s' "$state" | jq -r '.variants[0].value // empty')
if [ -z "$variant" ]; then
  printf 'toggle-witness: %s is not a multivariate flag\n' "$flag" >&2
  exit 3
fi
requested=$(printf '%s' "$state" | jq -r '.variants[0].weight // 0')

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
printf 'control 0\n%s 0\n' "$variant" > "$tmp"

i=1
while [ "$i" -le "$samples" ]; do
  value=$("$FLAGSMITH" evaluate --identity "tw-${flag}-${i}" --json --jq ".flags[\"$flag\"].value" 2>/dev/null || true)
  case "$value" in
    "$variant") awk -v k="$variant" '$1 == k { $2++ } { print }' "$tmp" > "$tmp.next" && mv "$tmp.next" "$tmp" ;;
    *) awk '$1 == "control" { $2++ } { print }' "$tmp" > "$tmp.next" && mv "$tmp.next" "$tmp" ;;
  esac
  i=$((i + 1))
done

seen_variant=$(awk -v k="$variant" '$1 == k { print $2 }' "$tmp")
seen_control=$(awk '$1 == "control" { print $2 }' "$tmp")
observed=$(awk -v v="$seen_variant" -v n="$samples" 'BEGIN { printf "%.1f", (v / n) * 100 }')
tolerance=$(awk -v r="$requested" 'BEGIN { d = r * 0.5; if (d < 2) d = 2; printf "%.1f", d }')
stamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
file="$EVIDENCE/${flag}-${requested}pct-$(date -u +%Y%m%dT%H%M%SZ).json"

jq -n --arg flag "$flag" --arg variant "$variant" --argjson samples "$samples" \
  --argjson seen_variant "$seen_variant" --argjson seen_control "$seen_control" \
  --argjson observed "$observed" --argjson requested "$requested" \
  --argjson tolerance "$tolerance" --arg at "$stamp" \
  '{flag:$flag,variant:$variant,samples:$samples,seen:{control:$seen_control,variant:$seen_variant},
    observed_pct:$observed,requested_pct:$requested,tolerance_pct:$tolerance,at:$at}' > "$file"

printf '{"flag":"%s","variant":"%s","samples":%s,"seen":{"control":%s,"%s":%s},"observed_pct":%s,"requested_pct":%s,"tolerance_pct":%s,"evidence":"%s"}\n' \
  "$flag" "$variant" "$samples" "$seen_control" "$variant" "$seen_variant" "$observed" "$requested" "$tolerance" "$file"

if awk -v o="$observed" -v r="$requested" -v t="$tolerance" 'BEGIN { d = o - r; if (d < 0) d = -d; exit !(d <= t) }'; then
  exit 0
fi
printf 'toggle-witness: observed split outside tolerance; stop and roll back\n' >&2
exit 4