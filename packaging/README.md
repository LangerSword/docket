# Packaging

Everything here feeds `scripts/release.py`; the user-facing guide is [INSTALL.md](../INSTALL.md).

| Path | What it is |
| --- | --- |
| `linux/in.langersword.Docket.desktop` | the desktop entry the archives, `.deb`, `.rpm` and Arch package install |
| `rpm/docket.spec`, `rpm/build.sh` | two RPMs (`docket`, `docket-desktop`) built from the release archives in a Fedora container |
| `arch/PKGBUILD.tmpl` | `docket-bin` and `docket-desktop-bin`, rendered with the release's SHA-256 digests |
| `homebrew/` | a formula (CLI + terminal UI) and a cask (desktop), rendered the same way |
| `scoop/`, `winget/` | Windows package-manager manifests, rendered the same way |

The `.deb` files are written by `scripts/release.py` itself (an `ar` of `control` and `data` tarballs), so
no Debian tooling is needed to build them. Templates end in `.tmpl` and use `{{PLACEHOLDER}}`; `release.py
render` fills them from `SHA256SUMS` and refuses to leave one unfilled, so a manifest can never name a digest
that was not computed from a file in the release.

```sh
make dist          # build what this machine can into dist/release
make dist-check    # verify it
make rpm           # the RPMs (needs Docker)
make manifests     # render the templates into dist/packaging
```

The webview (Tauri) desktop shell in `desktop/` keeps its own CI (`.github/workflows/desktop.yml`) and
`install-desktop.sh`; it is not part of a release.
