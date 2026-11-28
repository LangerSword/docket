# Docket Desktop

The Docket console as a native desktop shell. The web surface is shared with
the hosted `/app`; the network calls go through a Rust command instead of the
webview's `fetch`, so the app has one explicit, auditable bridge to the API.

## Why Tauri

- Rust owns the TCP/TLS request, timeouts and target checks.
- The window is the same reviewed release UI, not a second frontend.
- macOS, Windows and Linux use one code path.
- The bridge accepts HTTPS targets and a loopback API only. It rejects public
  `http://` bases and non-`/api/v1/` paths before opening a socket.

## Run

```sh
cd desktop
npm install
npm run build
npm run tauri dev
```

`npm run build` copies `docs/app` plus the shared fonts and favicon into
`desktop/dist`, rewrites the asset paths for the custom protocol, and leaves the
web app unchanged.

## Build a desktop binary

```sh
npm run tauri build -- --no-bundle
```

The binary lands in `src-tauri/target/release/docket-desktop`. Remove
`--no-bundle` to generate the platform installer bundles.

## Native bridge

`src-tauri/src/lib.rs` exposes one command:

```text
docket_api(base, path, body) -> { status, body }
```

It is the only network path used by the desktop UI. The frontend detects
`window.__TAURI__` and calls `invoke`; the browser console keeps using `fetch`.
No token is written to disk by the shell.

## CI

`.github/workflows/desktop.yml` builds and tests the Rust shell on Ubuntu,
macOS and Windows. Linux installs the WebKitGTK, GTK and AppIndicator packages
before `cargo check` and `npm run tauri build`.