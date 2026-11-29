<div align="center">

<img width="112" src="docs/assets/readme-mark.svg" alt="Docket mark">

# docket.

### Release decisions for Flagsmith experiments.

Audit the wiring. Gate the statistics. Refuse the release. Sign the record.

[Product site](https://docket.langersword.in/) ·
[Console](https://docket.langersword.in/app/) ·
[Docs](https://docket.langersword.in/docs/) ·
[Releases](https://github.com/LangerSword/docket/releases/latest)

</div>

---

Docket reads every experiment in a release, audits the wiring, gates the results and refuses the whole release when one case fails. The result is one signed docket: what shipped, what was blocked and why.

Flagsmith reports a win probability. Docket answers a different question: **may this release proceed?**

```text
$ docket --config demo/docket.release.toml release check

RELEASE: BLOCKED  (exit 2)  demo-release
  case 28 (checkout CTA): winner, leading red
  case 29 (express checkout): guardrail, leading red
    refund_requested moved the wrong way: [+205.4%, +1189.0%]
```

One winning case cannot rescue one failed guardrail. The release stays blocked, no flag is written, and the refusal is recorded.

## Quickstart

```sh
# 1. Install the CLI as one file
curl -fLO https://github.com/LangerSword/docket/releases/latest/download/docket_0.1.1.pyz
chmod +x docket_0.1.1.pyz
./docket_0.1.1.pyz --version

# 2. Run the self-hosted demo
git clone https://github.com/LangerSword/docket
cd docket
make demo

# 3. Open the console
https://docket.langersword.in/app/
```

`make demo` starts self-hosted Flagsmith, seeds three experiments, drives 1,600 shoppers per experiment, and prints the audit and gate result. The demo produces a blocked release and a guardrail refusal. The shoppers are scripted. The experiments, events, statistics and flag writes are real Flagsmith.

The [release page](https://github.com/LangerSword/docket/releases/latest) has the CLI, TUI, desktop app, Debian packages, Windows archives and `SHA256SUMS`.

<details>
<summary><strong>Gallery: console, TUI, Flagsmith, storefront</strong> (5 images)</summary>

<br>

<p align="center">
<a href="docs/media/console.png"><img src="docs/media/console.png" width="88%" alt="Docket web console showing a blocked recorded release"></a>
</p>

<p align="center"><sub><strong>Web console.</strong> One blocked case, one winner, eleven audit checks, and a release that cannot ship.</sub></p>

<p align="center">
<a href="docs/media/tui.png"><img src="docs/media/tui.png" width="48%" alt="Docket terminal UI showing a blocked release"></a>
<a href="docs/media/flagsmith-express.png"><img src="docs/media/flagsmith-express.png" width="48%" alt="Flagsmith Experimentation screen for express checkout"></a>
</p>

<p align="center"><sub><strong>Terminal.</strong> The same release in the TUI. <strong>Flagsmith.</strong> 1,600 shoppers, +151.2% lift.</sub></p>

<p align="center">
<a href="docs/shop-red.png"><img src="docs/shop-red.png" width="48%" alt="Storefront serving the red checkout variant"></a>
<a href="docs/shop-control.png"><img src="docs/shop-control.png" width="48%" alt="Storefront serving the control checkout variant"></a>
</p>

<p align="center"><sub><strong>Storefront.</strong> The red variant and the control, served by the same Flagsmith flag.</sub></p>

</details>

## What it does

Docket reads a `docket.release.toml` file. The file lists each experiment in the release.

- **Audit.** Check the warehouse, rollout, variant keys, control variant, metric events, events URL, traffic and sample ratio. Each failure returns a fix.
- **Gate.** Read the stored experiment results and return one of seven states. Exit code `0` is the only result that allows a release.
- **Refuse.** One broken case, losing case or guardrail blocks the whole release. Docket never ships the good cases alone.
- **Ship.** Require a cleared release and a typed `SHIP` confirmation. Write the winner to 100 percent and stop.
- **Record.** Write one signed release record. Any edit to a number, experiment ID or flag mutation invalidates the record.
- **Ledger.** Keep every decision in a local JSONL ledger. Verification works offline.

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

## Use Docket from an AI agent

Paste this into an agent that can run shell commands. It does not need to read the rest of the README.

```text
You are inside the Docket repository. Read README.md and the release file.
Run the demo with `make demo`. Then run `docket audit`, `docket gate`,
`docket release check` and `docket verify`. Do not write a flag unless the
release is CLEARED and I type SHIP. Report the docket, the exit code, the
failing case and anything you did not verify. Do not print a token.
```

Docket is a CLI and an HTTP API. The same decision path runs in CI, the TUI and the browser console.

## Surfaces

| Surface | Entry point | Notes |
| --- | --- | --- |
| Browser console | `docket.langersword.in/app/` | Release docket, audit, ship, signed record |
| Terminal UI | `docket` | Go and Charm Bubble Tea |
| Desktop app | `docket app` | Rust and egui, local profiles and ledger |
| HTTP API | `server/` | Stateless, public HTTPS targets only |
| GitHub Action | `action/` | Audit and gate on a pull request |

The TUI and desktop app use the same release engine and API. The TUI accepts mouse input and an optional command prompt. The desktop app keeps local profiles and records.

## Agent Skill: Toggle Witness

`skills/toggle-witness/` is an Agent Skill for the Flagsmith CLI. It completes one job. It snapshots a flag, samples identities through `flagsmith evaluate`, compares the split, requests a human approval, applies one step, and keeps the rollback state.

It refuses a flag with segment overrides, refuses a missing approval token, and never deletes a flag. The demo transcript is six lines. The identity loop stays in the shell, so the model sees only the summary.

- [Skill](skills/toggle-witness/SKILL.md)
- [Setup and workflow](skills/toggle-witness/README.md)
- [Demo video](https://github.com/LangerSword/docket/releases/download/v0.1.0/toggle-witness-demo.mp4)

## GitHub Action

```yaml
- uses: LangerSword/docket/action@v0.1.1
  with:
    base: https://flagsmith.example.com
    token: ${{ secrets.FLAGSMITH_TOKEN }}
    env: ${{ vars.FLAGSMITH_ENV }}
    experiment: "42"
```

The action installs Docket, runs the audit, gates the release and fails on a non-winning result. It comments the docket on the pull request.

## Demo

```sh
git clone https://github.com/LangerSword/docket
cd docket
make demo
```

The demo stack is in `docker-compose.yml`. It runs Flagsmith, Postgres, the task processor and an instrumented shop. The first run creates the flag, metric, experiment and demo events.

The three minute product film is [here](https://github.com/LangerSword/docket/releases/download/v0.1.0/docket-demo-v3.mp4).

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

The tests cover the seven states, guardrails, sample ratio mismatch, release aggregation, record signatures and ledger verification.

## Limits

- Docket reads Flagsmith result snapshots. Flagsmith refreshes results at most once every five minutes.
- Docket does not replace Flagsmith. It adds the release decision, the refusal and the signed record.
- Docket does not auto-ship. A human must type `SHIP` on a cleared live release.
- The API stores no session and no token.
- The demo shop is a fixture. It is not part of the installed product.

## Documentation

- [Terminal UI](tui/README.md)
- [Roadmap](ROADMAP.md)
- [API template](template.yaml)
- [Submission notes](SUBMISSION.md)

Built for **Toggle Wars, Track 03**, November 2026. MIT licence. See [LICENSE](LICENSE).

If Docket is useful, star the repository.