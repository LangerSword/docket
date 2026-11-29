---
name: toggle-witness
description: "Witness a Flagsmith rollout before widening it."
---

# Toggle Witness

A rollout is not the flag configuration. A rollout is what the SDK resolves for real identities.

Toggle Witness moves one multivariate flag through a controlled ramp. At each step, it samples identities through `flagsmith evaluate`, compares the observed split with the requested split, and writes the evidence. A human approves each production write. The previous flag state is the rollback.

## When to use it

- Ship a feature behind an existing multivariate Flagsmith flag.
- Move from 0 to 5, 25, 50 or 100 percent.
- Prove that the client sees the expected variant before widening traffic.
- Roll back to the exact pre-rollout weights.

Do not use it for flag deletion, segment redesign or experiment creation. Those are different jobs.

## Safety contract

- The skill never deletes a flag.
- The skill never writes without a human approval token.
- The approval token must contain the flag name and the requested percent.
- The skill saves the pre-change flag state before the first write.
- The skill refuses a flag with more than one non-control variant.
- The skill samples identities only. It does not store an identity or a token.
- The skill prints a summary, not raw flag JSON.
- `--yes` is used only after the approval check passes.

## Prerequisites

Install the Flagsmith CLI v2:

```sh
curl -fsSL https://get.flagsmith.com | sh
```

The CLI needs credentials for the target host. Use `flagsmith login` for a human session, or a host-scoped master API key for an agent:

```sh
export FLAGSMITH_API_KEY_localhost_8000='...'
export FLAGSMITH_API_URL='http://localhost:8000'
```

Run `flagsmith init` once in the repository. The generated `flagsmith.json` selects the project and environment. Do not commit a token.

## Workflow

Use four commands in order. Stop at every approval gate.

### 1. Inspect and snapshot

```sh
scripts/preflight.sh checkout_cta
```

The script prints the flag, its current variant, its weight and the exact snapshot path. It writes the snapshot under `witness/`.

### 2. Sample the current split

```sh
scripts/witness.sh checkout_cta 40
```

The script calls `flagsmith evaluate` for 40 deterministic identities. It prints a small JSON summary:

```json
{"flag":"checkout_cta","variant":"red","samples":40,"seen":{"control":38,"red":2},"observed_pct":5.0,"requested_pct":5}
```

Store the evidence file in the pull request or release note.

### 3. Ask for approval

Show the user the flag, the current split and the requested split. Ask for this exact token:

```text
checkout_cta=5
```

Do not continue without that token. Production changes need a human.

### 4. Apply the approved step

```sh
TW_APPROVE='checkout_cta=5' scripts/apply.sh checkout_cta 5
```

The script checks the token, calls `flagsmith flag update` with the requested variant weight and prints one line. It does not hide the confirmation behind an unconditional `--yes`.

Repeat `witness.sh` and `apply.sh` for 25, 50 and 100. Stop if the observed split is outside the tolerance or if a user aborts.

### Roll back

```sh
scripts/rollback.sh checkout_cta
```

The script restores the exact weight from the snapshot and prints the restored state. It needs no approval token because it returns to a state a human already approved.

## Token budget

- Use `--json` and `--jq` for every CLI read.
- Never ask the agent to read the full environment document.
- The witness script prints at most 12 lines.
- The apply script prints one line.
- The preflight script prints one line plus the snapshot path.
- Do not print a token, an identity list or a raw API response.

## Failure modes

| Symptom | Meaning | Action |
| --- | --- | --- |
| `missing flagsmith.json` | The directory is not bound to a project | Run `flagsmith init` |
| `no variants` | The flag is boolean | Use `flag enable`/`disable`, not this skill |
| `>1 non-control variant` | The flag is not a two-arm ramp | Refuse and ask for a two-arm flag |
| `observed outside tolerance` | The SDK resolves a different split | Stop and roll back |
| `401` or `403` | The CLI credential is invalid or host-scoped incorrectly | Fix credentials; do not retry blindly |
| `approval token mismatch` | The user did not approve this exact change | Stop |

## Evidence

Each witness file contains:

```json
{
  "flag": "checkout_cta",
  "variant": "red",
  "samples": 40,
  "seen": {"control": 38, "red": 2},
  "observed_pct": 5.0,
  "requested_pct": 5,
  "tolerance_pct": 5.0,
  "at": "2026-11-29T16:00:00Z"
}
```

The snapshot contains the previous flag value and variant weights. Keep both with the release.

## Why this is different

Most flag skills stop at `flag update`. Toggle Witness checks the result through the same evaluation path an SDK uses. That catches the unstable identifier, the wrong environment and the stale override before more users see the change.

Flagsmith is the mechanism. Without the flag, there is no rollout to witness.