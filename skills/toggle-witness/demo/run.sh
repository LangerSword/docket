#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
FLAG=${TW_FLAG:-tw_demo_demo}

if ! flagsmith flag get "$FLAG" --json >/dev/null 2>&1; then
  flagsmith --yes feature create "$FLAG" --description 'Toggle Witness demo' --enabled \
    --variants '[{"value":"new","weight":0}]' >/dev/null
fi

"$ROOT/scripts/preflight.sh" "$FLAG"
"$ROOT/scripts/witness.sh" "$FLAG" 100
TW_APPROVE="${FLAG}=5" "$ROOT/scripts/apply.sh" "$FLAG" 5
"$ROOT/scripts/witness.sh" "$FLAG" 100
"$ROOT/scripts/rollback.sh" "$FLAG"
