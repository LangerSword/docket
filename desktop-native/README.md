# Docket desktop (native)

A native Rust app (egui/eframe) for the Docket release-decision API. It shares no code with `docs/app`
or the Tauri `desktop/` project. It talks to the existing API contract in `server/app.py`:
`GET /api/v1/health`, `GET /api/v1/demo`, `POST /api/v1/release/check`, `POST /api/v1/release/ship`,
`POST /api/v1/verify`.

## Run

```fish
cd desktop-native
cargo run --release
```

Linux build dependencies (Debian/Ubuntu names): `libxkbcommon-dev libwayland-dev libx11-dev libxcursor-dev libxi-dev libxrandr-dev libgl1-mesa-dev`.
macOS and Windows need only a Rust toolchain plus the platform C toolchain (`ring` compiles C).

## Screens

- **Profile**: first-run landing page. API URL, Flagsmith URL, environment, release TOML, and
  session-only secrets. Validates every field (same rules as the server), tests the connection, previews the TOML.
- **Release**: check a release, read each experiment's verdict, arms, lift interval and audit checks,
  and ship a cleared release through a confirmation dialog. The dialog stays open while the request runs,
  shows a failure inline, and cannot be dismissed mid-request.
- **Ledger**: append-only `ledger.jsonl` (same format the Python CLI writes). Filter, import by path or
  drag-and-drop, verify signatures on this machine or through the API.

The Flagsmith token and the signing key are held in memory only and are never written to disk or logs.

## Themes

Seven, switched with one click on the swatches at the bottom of the sidebar (or `Ctrl+T` to cycle,
or the command palette). A theme is a palette plus a drawing style:

| Theme | Style |
|---|---|
| Dark, Light | flat, rounded, sections separated by a hairline |
| High contrast | flat, 1.5 px strokes, AAA text contrast |
| Midnight | flat, rounded, cool blue |
| Terminal | green phosphor, monospace, boxed square panels, `[ BADGES ]`, `> prompt_` headings |
| Amber CRT | the same ASCII style in amber |
| Pixel | PICO-8 style palette, VT323 pixel font, 2 px square borders, hard drop shadows, ASCII interval bars, a pixel-art logo |

A unit test checks every text pairing in every theme against WCAG AA (4.5:1), the high-contrast theme
against AAA (7:1), and focus rings and control borders against 3:1.
The pixel font is VT323 (SIL OFL 1.1), bundled with its license in `assets/fonts/`.

## Display scaling

The UI scales with the window, so a 4K fullscreen is not a postage-stamp UI:
an automatic factor (0.85x to 2x, in 5% steps) from the window's width in device-independent pixels,
times your own zoom. Content stays a centred column no wider than 1240 points on an ultrawide.
`F11` toggles fullscreen. Zoom is remembered in the profile.

## Shortcuts

`Ctrl` on Linux and Windows, `Cmd` on macOS. Press `F1` in the app for the live list, generated from the same table the key handler uses.

| Keys | Action |
|---|---|
| Ctrl+1 / 2 / 3 | Release / Ledger / Profile |
| Ctrl+, | Profile |
| Ctrl+R | Check release |
| Ctrl+Shift+S | Open the ship dialog (never ships by itself) |
| Ctrl+D | Load demo snapshot |
| Ctrl+S | Save profile (on the profile screen) |
| Ctrl+Shift+V | Verify every ledger record |
| Ctrl+F | Filter the ledger |
| Ctrl+T | Switch theme |
| Ctrl+K | Command palette |
| Ctrl+= / Ctrl+- / Ctrl+0 | Zoom in / out / reset |
| F11 | Toggle fullscreen |
| F1 or Ctrl+/ | Shortcut help |
| Up / Down | Move through cases or records |
| Esc | Close the topmost dialog |

## Security notes

- The token and signing key are sent only in a POST body, never in a URL, and the HTTP client refuses every
  redirect (a 3xx shows "check the API URL"). The profile screen warns when a non-local API URL is plain http.
- Ledger files are untrusted input. Imported text is length-bounded and stripped of control and bidi-override
  characters before display, a wrongly-typed field blanks only itself, and a non-ASCII timestamp cannot crash
  the renderer. Signed originals are never modified.

## Files

Profile and ledger live in the platform config/data directory (`directories` crate, `in.langersword.Docket`).
Set `DOCKET_DESKTOP_HOME=/some/dir` to keep both in one directory.

## Verify

```fish
cargo clippy --all-targets -- -D warnings
cargo test --no-fail-fast
```

Contract test against a real API. The server needs a moment to start, so wait for it:

```fish
cd ..
.venv/bin/python -m uvicorn server.app:app --port 8765 &
while not curl -sf http://127.0.0.1:8765/api/v1/health >/dev/null; sleep 0.5; end
cd desktop-native
env DOCKET_LIVE_API=http://127.0.0.1:8765 cargo test --test live_api
pkill -f "uvicorn server.app"
```

Without `DOCKET_LIVE_API` the three `live_api` tests pass trivially (they skip themselves).
`tests/python_compat.rs` checks that records signed by the real Python package verify here byte for byte.
`ci/desktop-native.yml` is a Linux/macOS/Windows matrix; it is inactive until copied to `.github/workflows/`.

Cross type-check for other platforms without a native C toolchain (TLS off):

```fish
rustup target add x86_64-pc-windows-gnu x86_64-apple-darwin aarch64-apple-darwin
cargo check --lib --bins --no-default-features --target x86_64-pc-windows-gnu
```

## Live demo against a real Flagsmith

With the demo stack up (`docker compose up -d && python demo/seed.py`):

```fish
desktop-native/scripts/demo.sh                 # opens on a live check of demo/docket.release.toml
desktop-native/scripts/demo.sh path/to/release.toml
DOCKET_THEME=pixel desktop-native/scripts/demo.sh
```

It starts the Docket API in private-target mode if needed, logs in with the documented demo admin
account, writes an isolated profile under `~/.cache/docket-desktop-demo` and launches the app with a live
check already running. Shipping is still your click: `Ctrl+Shift+S`, tick the box, enter the signing key.
Shipping consumes a running experiment (a completed one cannot ship twice), so re-seed to demo it again.

The one-shot, destructive live test `tests/live_ship.rs` ships a release through the real API and checks the
signature in Rust and on the server, the ledger, and that a second ship is refused. It is skipped unless
`DOCKET_LIVE_SHIP=1`; its header lists the variables. Point it at a throwaway stack only.

## Development hooks

`DOCKET_SHOT=out.png` saves a screenshot after a few frames and exits (it waits for an automatic check).
`DOCKET_SIZE=1400x900`, `DOCKET_THEME=pixel` (any theme name), `DOCKET_SCREEN=release|ledger|profile`,
`DOCKET_OVERLAY=help|palette|ship` and `DOCKET_AUTODEMO=1` (loads the built-in demo, no network)
make captures repeatable. `DOCKET_DEV_TOKEN`, `DOCKET_DEV_SIGNING_KEY` and `DOCKET_AUTOCHECK=1` supply the
secrets and start a live check; they live in memory like typed secrets, but an environment is readable by
your other processes, so use them for demos only. There is no auto-ship hook on purpose.

## Design notes

`docs/UX-NOTES.md` records what was observed in two shipped apps (Zed, Hermes Desktop) and what was applied.
