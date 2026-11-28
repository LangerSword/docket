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

## Keys

| Key | Action |
| --- | --- |
| `j` / `k` | move through profiles, then cases |
| `enter` | open the selected profile or demo |
| `n` | new connection, three steps |
| `d` | open the recorded demo |
| `t` | switch paper, ink or high-contrast theme |
| `a` | expand or fold the audit |
| `r` | replay the demo or re-run the live check |
| `s` | ship a cleared live release, after typing `SHIP` |
| `v` | verify the signed record |
| `w` | write the record to `docket-record.json` |
| `b` | back to the release room |
| `?` | help |
| `q` | quit |

A check never writes flags. Ship is available only on a live, cleared release.
The confirm screen requires the literal word `SHIP`.

## Layout

The wide view is a three-column docket: case rail, paper decision file, and
signed-record ledger. Below 112 columns the ledger folds away. Below 82 columns
the case rail becomes a one-line selector. The layout is tested at 120x36,
100x30, 80x24 and 60x20.

## Build every desktop OS

```sh
make tui-all
```

Outputs Linux amd64, macOS arm64 and amd64, and Windows amd64 binaries under
`build/`.