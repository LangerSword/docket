# Toggle Wars submission

**Project:** Docket, plus the Toggle Witness Agent Skill.

**Tracks:** 03 Build on Open Source Flagsmith, 04 Flagsmith Agent Skills.

**Repository:** https://github.com/LangerSword/docket

## One line

Docket turns a Flagsmith experiment into a signed release decision; Toggle Witness proves that the winning flag split reaches the SDK before the ramp widens.

## Track 04 answer

Toggle Witness is in [skills/toggle-witness](skills/toggle-witness). It uses the Flagsmith CLI for the whole job:

1. `flagsmith flag get` snapshots the flag.
2. `flagsmith evaluate` samples deterministic identities through the SDK path.
3. `flagsmith flag update --weight` applies one approved step.
4. The same witness runs again and stores the evidence.
5. `rollback.sh` restores the snapshot.

It is small on purpose. The identity loop stays in the shell, so the model sees six lines and about 237 tokens. It refuses a flag with segment overrides because those can make a 5 percent default serve a different split. It refuses a write unless `TW_APPROVE` contains the exact flag and percent. It never deletes a flag.

Demo: https://github.com/LangerSword/docket/blob/main/skills/toggle-witness/demo/toggle-witness-demo.mp4

Skill spec: https://github.com/LangerSword/docket/blob/main/skills/toggle-witness/SKILL.md

Implementation: https://github.com/LangerSword/docket/tree/main/skills/toggle-witness

## How Flagsmith is used

Flagsmith is the mechanism, not a wrapper. Docket reads experiment results and feature states from a self-hosted Flagsmith, checks the release against the stated metric, and refuses the ship when the evidence is missing. Toggle Witness then proves the rollout split through `flagsmith evaluate`, records the result, and keeps the previous state for rollback.

Without Flagsmith there is no flag to evaluate, no experiment to decide and no split to witness.

## Demo video

Docket demo: https://github.com/LangerSword/docket#run-the-demo

Toggle Witness demo: https://github.com/LangerSword/docket/blob/main/skills/toggle-witness/demo/toggle-witness-demo.mp4

## What is real

- 132 Python tests pass.
- The API and console run against a real self-hosted Flagsmith.
- The skill ran against a local Flagsmith: 100 identities, 5 percent request, 6 percent observed, then rollback.
- Release v0.1.0 is public with CLI, TUI, desktop, Debian and checksums.
- The TUI and desktop app build on Linux. macOS and Windows archives are in the release workflow.

## Limits

- Toggle Witness supports one non-control variant and refuses segment overrides.
- Simulated identity samples are evidence of the split, not production traffic.
- Docket reads a snapshot; it does not stream live events.
- No automatic production deploy.