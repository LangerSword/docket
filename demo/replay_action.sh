#!/usr/bin/env bash
# Replay the shell steps of action/action.yml against a real Flagsmith, on this machine.
#
# GitHub is not involved: this runs the same `docket audit` and `docket gate` commands the composite
# action runs ("Audit wiring", "Gate the release") and builds the same pull-request comment body, with
# the ${{ inputs.* }} expressions replaced by the variables below. It proves the commands, the exit
# codes and the comment text work against your instance; it does not prove the action is wired into
# your repository (checkout, secrets, a runner that can reach your Flagsmith).
#
#   DOCKET_TOKEN=... ENV_KEY=... EXPERIMENT=42 EVENTS_URL=http://localhost:8100/api/ \
#       demo/replay_action.sh path/to/docket.toml
#
# Needs a `docket` on PATH (pip install the repo, or a wrapper around `python -m docket.cli`).
# Read-only: it never runs `ship`. Exit status is the gate's, like the action's.
set -u

CONFIG=${1:?usage: replay_action.sh path/to/docket.toml}
: "${DOCKET_TOKEN:?set DOCKET_TOKEN (python3 deploy/flagsmith/setup.py token)}"
: "${ENV_KEY:?set ENV_KEY to the environment key}"
: "${EXPERIMENT:?set EXPERIMENT to the experiment id}"
export DOCKET_TOKEN DOCKET_BASE="${DOCKET_BASE:-http://localhost:8100}"
export DOCKET_ACTOR="${DOCKET_ACTOR:-replay}" EVENTS_URL="${EVENTS_URL:-}"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$CONFIG" "$work/docket.toml"   # the action reads ./docket.toml from the checked-out repository
cd "$work" || exit 2

echo "== step: Audit wiring"
args=(--env "$ENV_KEY" --experiment "$EXPERIMENT")
if [ -n "$EVENTS_URL" ]; then args+=(--events-url "$EVENTS_URL"); fi
set +e
docket --config "docket.toml" audit "${args[@]}" | tee audit.txt
audit_code=${PIPESTATUS[0]}
echo "code=$audit_code   (the action writes this to \$GITHUB_OUTPUT)"

echo
echo "== step: Gate the release"
set +e
docket --config "docket.toml" gate \
  --env "$ENV_KEY" --experiment "$EXPERIMENT" --json \
  > docket.json
code=$?
docket --config "docket.toml" gate \
  --env "$ENV_KEY" --experiment "$EXPERIMENT" > docket.txt || true
cat docket.txt
echo "gate exit code: $code   (the action's job fails on anything but 0)"

echo
echo "== step: Comment on the pull request (body only; the action posts it with gh)"
{
  echo "### Docket"
  echo '```'
  cat docket.txt 2>/dev/null || echo "gate did not produce output"
  echo '```'
  if [ -s audit.txt ]; then
    echo "<details><summary>Wiring audit</summary>"
    echo
    echo '```'
    cat audit.txt
    echo '```'
    echo "</details>"
  fi
} > comment.md
cat comment.md
exit $code
