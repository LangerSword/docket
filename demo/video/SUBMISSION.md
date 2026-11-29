# Docket: submission copy

Video: `~/Videos/docket/docket-demo-v2.mp4` (3:00, 1920x1080, 30 fps, captions only, no voice, no music from any other project).
Upload it and put the link below. The repo is https://github.com/LangerSword/docket.

## One line
Docket decides whether a Flagsmith experiment is allowed to ship, and refuses, with the numbers, when it is not.

## The problem
A Flagsmith experiment page gives you a probability and leaves the release decision to whoever is awake. That fails three ways:
the instrumentation can lie silently (a variation with no key, a misspelled event, events sent to Flagsmith Cloud instead of
your instance), a point estimate is not a decision (a +75% lift with 100% chance to win can hide refunds up 5x), and the decision
leaves no record. The free self-hosted tier has no approval workflow.

## How Flagsmith fits in
Flagsmith (open source, self-hosted, free image 2.294.0) runs the experiment and computes the statistics from SDK events.
Docket reads those results over Flagsmith's REST API and adds what Flagsmith does not: it audits the wiring, gates the release
on the statistics and the guardrail metrics, writes the winner to 100% through the experiment's own rollout, and signs the
decision. Flagsmith stays the system of record; Docket is the governance layer.

## What is real in the video
- Every command output is the real `docket` CLI against a real self-hosted Flagsmith on this machine, captured and replayed.
- Traffic is real SDK traffic: one unique identity per synthetic user through the Flagsmith Python SDK (the 16-scenario run
  sent 60,000+ users; Flagsmith recorded exactly what was sent).
- The ship is real: the TUI connects, runs a live check, ships, and a fresh sample of 200 users goes from about half on the
  winner (98) to all 200. Flagsmith reports the experiment `completed` and the signed record verifies; a record with one
  edited number fails verification.
- Docket bugs the real Flagsmith exposed were fixed and tested: `ship` used to leave users on the old split while REST said
  "completed, 100%"; a null inference crashed `gate`; lower-is-better metrics were called `losing`; the decision could be
  taken on the wrong metric.

## What it is
- `docket` CLI (Python, stdlib only): audit, gate, ship, verify, release, ledger, report, doctor, install.
- `docket-tui` (Go): a mouse- and keyboard-driven release workspace.
- `docket-desktop` (Rust, egui): a native window over the same API.
- Release channels: install script, archives for six platforms, single-file CLI, wheel, .deb, .rpm, Arch, Docker, a Windows
  portable zip (INSTALL.md).

## Not claimed (so a reviewer is never surprised)
Flagsmith Cloud was not tested. The GitHub Action has not run on GitHub. The desktop app's ship dialog was not clicked through
(it uses the same API call as the TUI). Homebrew, Scoop and winget manifests are rendered but not published. `install.ps1` has
not been run on Windows. The Docker image and release files are not published until a `vX.Y.Z` tag is pushed.

## Reproduce it
```sh
python3 deploy/flagsmith/setup.py                      # a real Flagsmith on :8100, no account
~/gt-venv/bin/python demo/groundtruth.py --no-ship     # the 16 scenarios; leaves a winner unshipped
~/gt-venv/bin/python demo/verify_real_ship.py --config <run>/reserved/docket.toml --ship
```
Rebuild the film: `demo/video/` (`capture_cli.py`, `ship_scene.py`, `build_data.py`, `record.cjs`, `compose.py`).
