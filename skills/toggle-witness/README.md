# Toggle Witness

**Witness a Flagsmith rollout before you widen it.**

Toggle Witness is an Agent Skill for the Flagsmith CLI. It moves one multivariate flag through a controlled ramp. At each step, it samples identities through `flagsmith evaluate`, compares the observed split with the requested split, and saves the evidence. A human approves each write. The saved flag state is the rollback.

## Why

A flag update can return success while the SDK still resolves a different split. A segment override, a stale identity override or the wrong environment can make a 5 percent ramp serve 50 percent of users.

Toggle Witness checks the result through the same evaluation path an SDK uses. It stops the ramp when the observed split is outside tolerance.

## Install

Install the Flagsmith CLI:

```sh
curl -fsSL https://get.flagsmith.com | sh
```

Install the skill:

```sh
mkdir -p ~/.claude/skills
cp -r toggle-witness ~/.claude/skills/
```

The skill uses the CLI, `jq` and a POSIX shell. It needs no other dependency.

## Use

```sh
cd your-repository
flagsmith init

# 1. Snapshot the flag and show the current split
~/.claude/skills/toggle-witness/scripts/preflight.sh checkout_cta

# 2. Sample identities through the SDK evaluation path
~/.claude/skills/toggle-witness/scripts/witness.sh checkout_cta 100

# 3. Ask a human. The approval token is the flag and the percent.
#    Example: checkout_cta=5
TW_APPROVE='checkout_cta=5' \
  ~/.claude/skills/toggle-witness/scripts/apply.sh checkout_cta 5

# 4. Witness again, then ramp to 25, 50 and 100
~/.claude/skills/toggle-witness/scripts/witness.sh checkout_cta 100
```

Roll back to the snapshot:

```sh
~/.claude/skills/toggle-witness/scripts/rollback.sh checkout_cta
```

## Safety

- The skill never deletes a flag.
- The skill refuses a flag with segment overrides.
- The skill refuses a flag with more than one non-control variant.
- The skill requires `TW_APPROVE` with the exact `flag=percent` token.
- The skill saves the previous flag state before the first write.
- The skill prints a summary. It does not print a token, an identity list or raw flag JSON.
- `--yes` is used only after the approval check passes.

## Flagsmith use

- `flagsmith flag get` captures the current value and variant weight.
- `flagsmith evaluate` samples the SDK result for deterministic identities.
- `flagsmith flag update --weight` applies the approved ramp.
- `flagsmith` reads project and environment from `flagsmith.json`.
- A host-scoped master key or `flagsmith login` provides the credential. The skill never reads the key.

## Token efficiency

- Every CLI read uses `--json` and `--jq`.
- The agent sees a 12-line summary.
- The sample loop runs in the shell, not in the model.
- The apply step prints one line.
- No environment document is sent to the model.

Measured demo transcript: 948 bytes, 36 words, six output lines, about 237 cl100k tokens. The transcript contains no raw flag JSON and no token.

## Evidence

`witness/` contains one snapshot and one evidence file per step:

```json
{
  "flag": "checkout_cta",
  "variant": "red",
  "samples": 100,
  "seen": {"control": 94, "red": 6},
  "observed_pct": 6.0,
  "requested_pct": 5,
  "tolerance_pct": 2.5
}
```

Keep the files with the pull request or release.

## Limits

- The skill supports one non-control variant. A three-arm flag needs a separate plan.
- The skill does not create an experiment or a metric.
- The skill does not delete a flag or edit code.
- A production deployment still needs the human approval that production policy requires.

## Demo

See [demo/run.sh](demo/run.sh). It creates a two-arm flag in a local Flagsmith, then runs preflight, witness, an approved 5 percent step and rollback.

The recorded demo is [here](https://github.com/LangerSword/docket/releases/download/v0.1.0/toggle-witness-demo.mp4).

## Licence

MIT. See [LICENSE](LICENSE).