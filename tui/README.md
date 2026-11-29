# docket-tui

A full-screen release workspace for Docket, driven by arrows and the mouse. It reads the same release
docket as the web console and the desktop app: every experiment in a release, its verdict and interval,
the audit, and the signed record. The recorded demo is embedded, so it opens on a real blocked release
without a server.

## Run

```sh
make tui-install        # builds with Go and installs ~/.local/bin/docket-tui
docket                  # the TUI
docket tui --theme omh  # the TUI, with its own flags
docket app              # the desktop app
docket audit ...        # any other command is the CLI, as before
```

`docket` finds `docket-tui` and `docket-desktop` on your `$PATH`, then in `~/.local/bin` and this
repository's build directories, and says how to build whichever is missing.

It opens straight on the release. Tokens and signing keys come from the environment or are typed into
the connection flow; they are held in memory and never written to disk.

```sh
DOCKET_BASE=https://flagsmith.example.com \
DOCKET_ENV=your_environment_key \
DOCKET_TOKEN=your_admin_token \
DOCKET_SIGNING_KEY=your_signing_key \
docket tui --api https://o4a2j9qqle.execute-api.ap-south-1.amazonaws.com/Prod \
  --config demo/docket.release.toml
```

## Using it

Three tabs, switched with `1` `2` `3`, `[` `]`, or a click on the tab bar:

- **Release**: four headline tiles (verdict, experiments, audit, record); the experiments with their own
  interval bars and release context on the left; a forest plot of every experiment's lift and 95% interval
  on one shared axis, with the selected case's detail (traffic split, conversion by arm, per-1,000
  effect, why, next step) in the middle; the audit as a matrix of checks by experiment, the record and
  the ledger history on the right.
- **Ledger**: summary tiles, the records, decisions over time (and who signed and acted), the selected
  record's facts and its raw signed JSON.
- **Connections**: the demo, saved profiles and a new connection, with what each will run (its release
  config, or the recorded docket).

Nothing needs typing. Everything drawn is clickable, and the key bar at the bottom is a row of buttons.

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k` | select an experiment, audit check, record or connection |
| `tab`, `←` `→` / `h` `l` | switch between the experiments and the audit |
| `1` `2` `3`, `[` `]` | release, ledger, connections |
| `pgup` `pgdn` | scroll a panel taller than its card |
| `c` | check the release (the demo reopens) |
| `s` | ship a cleared live release; asks you to type `SHIP` |
| `v` / `V` | verify the record / every record in the ledger, offline |
| `w` | write the record to `docket-record.json`, exactly as signed |
| `i` | import records into the ledger |
| `n` `o` `d` | new connection, open a saved profile, the demo |
| `t` / `T` | next theme / theme picker with a live preview of the whole screen |
| `/` | filter experiments as you type; `esc` clears |
| `:` | an optional command prompt (below) for people who prefer typing |
| `?`, `q` | the key sheet, quit (refused while a ship is in flight) |

The mouse: click an experiment, audit row, record, tab, tile, key-bar item or the theme name; the wheel
moves the list under the pointer, and rows light up under the pointer.

A check never writes flags. Ship is available only on a live, cleared release, and a shipped release stays
locked until you check again.

### The optional command prompt

`:` opens a prompt at the bottom; `enter` runs it, `esc` closes it.

| Command | Action |
| --- | --- |
| `demo` / `open <profile>` / `new` | open the demo, a saved connection, or start a connection |
| `check` | re-run the release check |
| `case <id>` | jump to an experiment |
| `search <text>` | filter cases by id, label or state |
| `theme [name]` / `themes` | switch palette (no name cycles) / pick from a list |
| `ledger` / `import <path>` | the ledger / add records from a JSON or JSONL file |
| `ship` / `verify [all]` / `write` | as the keys above |
| `status` / `help` / `quit` | print the docket state, the key sheet, leave |

## Ledger

The Ledger tab (`2`) is the append-only record of decisions. It is the same JSONL file the Python CLI
(`--ledger`, `docket ledger`) and the desktop app read and extend, so all three share one history:

| Platform | Default location |
| --- | --- |
| Linux | `$XDG_DATA_HOME/docket/ledger.jsonl` (`~/.local/share/docket/ledger.jsonl`) |
| macOS | `~/Library/Application Support/in.langersword.Docket/ledger.jsonl` |
| Windows | `%APPDATA%\langersword\Docket\data\ledger.jsonl` |

`DOCKET_LEDGER` names a file explicitly; `DOCKET_DESKTOP_HOME` moves the whole data directory (the
desktop app honours it too). A successful ship saves its signed record here automatically.

`v` and `V` (or `verify`, `verify all`) check signatures on your machine, offline, against the HMAC key in
`DOCKET_SIGNING_KEY` (or the one you typed into the connection flow). The canonical-JSON encoding is
byte-compatible with the Python and Rust implementations, and a test checks it against a record signed
by the real Python package. Unreadable ledger lines are reported with their line number and skipped;
the file is never rewritten.

## Layout and size

Every tab is cards on one painted canvas, laid out by arithmetic, and the mouse rectangles are the same
numbers. Three tiers: at 150 columns and above the release tab has three columns; from 110 two (the audit
beside the detail); below that one, with `tab` swapping the detail and the audit, and a one-line summary
instead of tiles when the window is short. The minimum is 40x14; below that the app says what size it needs.
Cards are sized to their content and the remainder goes to something worth reading (the ledger history, the
raw signed record, the release config), not to an empty box. A test measures how much of each tab is blank.

## Themes

Fifteen, switched with `theme <name>` or picked from `themes`. They fall into three families:

- **docket**: `hermes` (the default: navy `#101014`, surface `#1a1a2e`, gold `#FFD700`, bronze rules),
  `hermes-light`, `paper`, `high`.
- **desktop**: `dark`, `light`, `contrast`, `midnight`, `terminal`, `amber`, `pixel`. The same palettes as
  the desktop app, so a name means one look in both; a test compares them with the Rust source.
- **Hermes skins**: every `$HERMES_HOME/skins/*.yaml` (default `~/.hermes/skins`), including the four
  OH-MY-HERMES skins `omh`, `omh-amber`, `omh-crimson` and `omh-mono`, which are embedded so they work on
  a machine without Hermes. A skin of the same name in your skin directory wins, so `omh setup` refreshing
  the file is picked up without rebuilding. A skin's prompt symbol is used for the prompt.

A palette is a starting point, not a promise that text can be read. Every colour is lifted to a readable
contrast against the surface it is drawn on (panel text against the panel, header and footer text against
the canvas), and a test checks every theme. The theme you pick is remembered in `~/.config/docket/config.json`.

## Portable mode

An empty file named `docket-portable` next to `docket-tui` (or `DOCKET_PORTABLE=1`) keeps the saved theme,
profiles and the ledger in a `docket-data` folder beside the program, so a copy on a USB stick takes them along.
The desktop app uses the same marker and folder, so the two share one ledger. `DOCKET_DESKTOP_HOME` and
`DOCKET_LEDGER` still win. The Windows portable zip ships with the marker.

## Security

- The HTTP client never follows a redirect. Go re-sends a POST body on 307 and 308, and the body carries
  the admin token and the signing key; a test proves a redirect target never receives them.
- A signed record is kept as the server's exact bytes. It is displayed through a typed view, but verify,
  write and the ledger use the original, so nothing the program does can invalidate a signature.
- Ledger, skin and API text is untrusted: length-bounded, with control characters and bidirectional
  overrides replaced before it is drawn.

## Develop

```sh
cd tui && go vet ./... && go test ./...
docket-tui --snapshot --screen decision --theme omh --width 170 --height 46   # one screen as text
make tui-all                                                                # Linux, macOS (both), Windows
```

The tests sandbox `HOME`, the config, data and ledger directories and `HERMES_HOME` for the whole binary,
so a test run never touches your real files. The layout tests measure `compose()` before the final clamp
across 16 screens and 13 window sizes, and check that essential content stays visible; another walks the
real ANSI output and fails if text sits on the wrong background.

See `REA-hermes.md` for the study of the Hermes TUI behind the palettes and the composer.
