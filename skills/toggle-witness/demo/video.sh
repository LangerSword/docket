#!/bin/sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
FLAG=tw_demo_demo

printf '\nTOGGLE WITNESS\nA 5 percent ramp is not a 5 percent SDK split.\n\n'
sleep 2
"$ROOT/scripts/preflight.sh" "$FLAG"
sleep 2
printf '\nSDK WITNESS / before\n'
"$ROOT/scripts/witness.sh" "$FLAG" 100
sleep 3
printf '\nAPPROVED RAMP\n'
TW_APPROVE="${FLAG}=5" "$ROOT/scripts/apply.sh" "$FLAG" 5
sleep 2
printf '\nSDK WITNESS / after\n'
"$ROOT/scripts/witness.sh" "$FLAG" 100
sleep 3
printf '\nROLLBACK / previous state\n'
"$ROOT/scripts/rollback.sh" "$FLAG"
sleep 3
printf '\nThe evidence stays with the release.\n'
sleep 2
