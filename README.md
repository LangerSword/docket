# Docket

**Release decisions for Flagsmith experiments.** One docket covers every
experiment in a release. Docket audits the wiring, gates the statistics, refuses
the release when one case fails, and signs the decision.

Flagsmith reports a win probability. Docket answers a different question: may
this release proceed?

```text
$ docket --config demo/docket.release.toml release check

RELEASE: BLOCKED  (exit 2)  demo-release
  case 28 (checkout CTA): winner, leading red
  case 29 (express checkout): guardrail, leading red
    refund_requested moved the wrong way: [+205.4%, +1189.0%]
```

[Product site](https://langersword.github.io/docket/) ·
[Console](https://langersword.github.io/docket/app/) ·
[Docs](https://langersword.github.io/docket/docs/) ·
[Releases](https://github.com/LangerSword/docket/releases/latest)

## What it does

Docket reads a `docket.release.toml` file. The file lists each experiment in the
release.

- **Audit.** Docket checks the warehouse, rollout, variant keys, control
  variant, metric events, events URL, traffic and sample ratio. Each failure
  returns a fix.
- **Gate.** Docket reads the stored experiment results and returns one of seven
  states. Exit code `0` is the only result that allows a release.
- **Refuse.** One broken case, losing case or guardrail blocks the whole
  release. Docket never ships the good cases alone.
- **Ship.** A ship requires a cleared release and a typed `SHIP` confirmation.
  Docket writes the winner to 100 percent and stops.
- **Record.** Docket writes one signed release record. Any edit to a number,
  experiment ID or flag mutation invalidates the record.
- **Ledger.** The local JSONL ledger keeps every decision. Verification works
  offline.

## How it works

```text
docket.release.toml
        |
        v
   audit every case
        |
        v
   gate every case  -->  BLOCKED  (one case failed)
        |                    |
        |                    +--> no flag writes
        v
     CLEARED
        |
        v
  ship with typed SHIP
        |
        v
  signed record + ledger
```

Three decisions carry the product:

1. **Audit before the number.** A result from a keyless variant or a dead arm is not evidence. Docket blocks the result before the gate.
2. **Aggregate the release, not the experiment.** A checkout winner cannot rescue an express guardrail. One refusal stops the release.
3. **Record the decision.** Docket writes the signed record and the flag mutation. A screenshot is not a decision record.

## Install

Download the latest release:

**https://github.com/LangerSword/docket/releases/latest**

The release page contains the CLI, terminal UI, desktop app and packages. It also contains the Windows archive and `SHA256SUMS`.

```sh
# CLI as one file
curl -fLO https://github.com/LangerSword/docket/releases/latest/download/docket_0.1.0.pyz
chmod +x docket_0.1.0.pyz
./docket_0.1.0.pyz --version

# Terminal UI, Linux amd64 archive
tar -xzf docket-tui_0.1.0_linux_amd64.tar.gz
./docket-tui

# Desktop app, Linux amd64 archive
tar -xzf docket-desktop_0.1.0_linux_amd64.tar.gz
./docket-desktop
```

The release page lists every platform and archive. The release notes give the
checksum and uninstall steps.

## Use

```sh
docket audit                 # check the wiring
docket gate                  # read the decision, exit code 0..3
docket ship --confirm        # ship only a cleared winner
docket verify record.json    # verify one signed record
docket ledger verify         # verify every signed record
docket release check         # check every case in the release file
docket release ship          # ship a cleared release
```

The browser console follows the same flow without a signup. It stores the
Flagsmith token in memory for the tab.

## Surfaces

| Surface | Entry point | Notes |
| --- | --- | --- |
| Browser console | `/app/` | Release docket, audit, ship, signed record |
| Terminal UI | `docket` | Go and Charm Bubble Tea |
| Desktop app | `docket app` | Rust and egui, local profiles and ledger |
| HTTP API | `server/` | Stateless, public HTTPS targets only |
| GitHub Action | `action/` | Audit and gate on a pull request |

The TUI and desktop app use the same release engine and API. The TUI accepts
mouse input and offers an optional command prompt. The desktop app keeps local
profiles and records.

## Agent Skill: Toggle Witness

`skills/toggle-witness/` is an Agent Skill for the Flagsmith CLI. It takes an agent through one complete job: inspect and snapshot a multivariate flag, sample identities through `flagsmith evaluate`, compare the observed split with the requested split, request a human approval token, apply one gradual step, and keep the exact rollback state.

It refuses a flag with segment overrides, refuses a missing approval token, and never deletes a flag. The demo transcript is six lines. The skill keeps the identity loop in the shell, so the model sees only the summary.

- [Skill](skills/toggle-witness/SKILL.md)
- [Setup and workflow](skills/toggle-witness/README.md)
- [Demo video](https://github.com/LangerSword/docket/releases/download/v0.1.0/toggle-witness-demo.mp4)

## GitHub Action

```yaml
- uses: LangerSword/docket/action@v0.1.0
  with:
    base: https://flagsmith.example.com
    token: ${{ secrets.FLAGSMITH_TOKEN }}
    env: ${{ vars.FLAGSMITH_ENV }}
    experiment: "42"
```

The action installs Docket and runs the audit. It gates the release and fails on a non-winning result. It comments the docket on the pull request.

## Run the demo

```sh
git clone https://github.com/LangerSword/docket
cd docket
make demo
```

`make demo` starts self-hosted Flagsmith, seeds three experiments, drives 1,600
shoppers per experiment, and prints the audit and gate result. The demo produces a blocked release and a guardrail refusal. The demo scripts the shoppers. The experiments,
events, statistics and flag writes are real Flagsmith.

## Verification

```text
Python engine       132 tests pass
Go TUI              go test ./... passes
Rust desktop        cargo test passes
CI                  Python, TUI and desktop workflows on Linux, macOS and Windows
```

```sh
make test
make tui-test
make desktop-check
```

The tests cover the seven states, guardrails, sample ratio mismatch, release
aggregation, record signatures and ledger verification.

## Limits

- Docket reads Flagsmith result snapshots. Flagsmith refreshes results at most
  once every five minutes.
- Docket does not replace Flagsmith. It adds the release decision, the refusal
  and the signed record.
- Docket does not auto-ship. A human must type `SHIP` on a cleared live release.
- The API stores no session and no token.
- The demo shop is a fixture. It is not part of the installed product.

## Documentation

- [Terminal UI](tui/README.md)
- [Roadmap](ROADMAP.md)
- [API template](template.yaml)

Built for **Toggle Wars, Track 03**, November 2026. MIT licence. See
[LICENSE](LICENSE).

If Docket is useful, star the repository.