# docket-tui

A terminal release room for Docket. It reads the same release docket as the web
console: every experiment in a release, its verdict, the audit checks, and the
signed record. The demo snapshot is embedded, so the binary opens with a real
blocked release without a server.

## Run

```sh
make tui-install
docket
```

`docket` with no arguments opens the TUI. Any argument goes to the Python CLI,
for example `docket audit` or `docket release check`. `docket app` opens the
desktop shell.

The first screen is a release room: the recorded demo, saved profiles, and a
three-step `n` connection flow. Tokens and signing keys are read from the
environment or prompted in the flow; profiles never store them.

```sh
DOCKET_BASE=https://flagsmith.example.com \
DOCKET_ENV=your_environment_key \
DOCKET_TOKEN=your_admin_token \
DOCKET_SIGNING_KEY=your_signing_key \
./build/docket-tui --api https://o4a2j9qqle.execute-api.ap-south-1.amazonaws.com/Prod \
  --config demo/docket.release.toml
```

The same values can be entered inside the TUI with `c`. The token and signing
key stay in the process; they are never written to disk by the TUI.

## Commands

The composer at the bottom is the primary interaction. Type a command and press
enter. Only `esc`, `enter`, `tab` inside the connection form and `ctrl+c` remain
as structural keys.

| Command | Action |
| --- | --- |
| `demo` | open the recorded release |
| `open <profile>` | open a saved connection |
| `new` | start the three-step connection flow |
| `check` | re-run the release check |
| `case <id>` | jump to an experiment |
| `next` / `prev` | move through cases |
| `search <text>` | filter cases by id, label or state |
| `audit [on\|off]` | expand or fold the audit |
| `theme [name]` | `hermes`, `hermes-light`, `paper`, `high` |
| `ship` | ship a cleared live release, then type `SHIP` to confirm |
| `verify` | verify the signed record |
| `write` | write the record to `docket-record.json` |
| `back` | return to the release room |
| `status` | print the current docket state |
| `help` | show the command sheet |
| `quit` | leave Docket |

A check never writes flags. Ship is available only on a live, cleared release.

## Layout

The ordinary view is a case rail and a single decision column. The signed-record
rail appears only above 150 columns. Below 90 columns the rail becomes a one-line
case selector. The command composer and status rule stay visible at every size.
The layout is tested at 120x36, 100x30, 80x24 and 60x20.

## Themes

The default `hermes` palette copies the seed colours used by the Hermes TUI:
navy canvas `#101014`, navy surface `#1a1a2e`, warm text `#FFF8DC`, gold accent
`#FFD700` and bronze rules `#CD7F32`. `hermes-light` uses the light-terminal
seeds. See `REA-hermes.md` for the evidence and the contrast measurements.

## Build every desktop OS

```sh
make tui-all
```

Outputs Linux amd64, macOS arm64 and amd64, and Windows amd64 binaries under
`build/`.