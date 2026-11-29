# Installing Docket

Docket is three programs that share one release engine: the **`docket`** command (Python, one file),
**`docket-tui`** (the terminal release room) and **`docket-desktop`** (the native window). Pick whichever
way suits the machine; after any of them, `docket doctor` shows what you have and where.

| You want | Use |
| --- | --- |
| The fastest path on Linux or macOS | [the install script](#install-script-linux-and-macos) |
| Windows | [install.ps1](#windows) or [Scoop](#scoop) |
| Just the CLI, in Python | [pipx / uv / pip](#python) or [one file](#the-cli-as-one-file) |
| A system package | [.deb](#debian-and-ubuntu), [.rpm](#fedora-rhel-opensuse), [Arch](#arch-linux) |
| macOS with a package manager | [Homebrew](#homebrew) |
| A server or CI | [Docker](#docker) or the [GitHub Action](#github-action) |
| To read the code first | [from source](#from-source) |

Every release also publishes a [`SHA256SUMS`](#verify-what-you-downloaded) file and build-provenance
attestations. A real, self-hosted Flagsmith to point Docket at is in
[docs/real-flagsmith.md](docs/real-flagsmith.md).

## What each release contains

| File | What it is |
| --- | --- |
| `docket-tui_<v>_{linux,darwin,windows}_{amd64,arm64}.{tar.gz,zip}` | the terminal UI, six platforms, statically linked (no glibc requirement) |
| `docket-desktop_<v>_{linux,darwin}_{amd64,arm64}.tar.gz`, `..._windows_amd64.zip` | the native desktop app, built on each platform |
| `docket-portable_<v>_windows_amd64.zip` | both Windows programs plus the `docket-portable` marker: unzip anywhere, data stays beside them |
| `docket_<v>.pyz` | the CLI as one file; runs on any Python 3.11+ |
| `docket-<v>-py3-none-any.whl`, `docket-<v>.tar.gz` | the CLI as a Python package |
| `docket_<v>_{amd64,arm64}.deb`, `docket-desktop_<v>_{amd64,arm64}.deb` | Debian and Ubuntu |
| `docket-<v>-1.<dist>.x86_64.rpm`, `docket-desktop-<v>-1.<dist>.x86_64.rpm` | Fedora, RHEL and openSUSE |
| `packaging-manifests.tar.gz` | Homebrew formula and cask, Scoop manifests, winget manifests and an Arch `PKGBUILD`, filled in with this release's checksums |
| `SHA256SUMS` | the digest of every file above |

## Install script (Linux and macOS)

```sh
curl -fsSL https://raw.githubusercontent.com/LangerSword/docket/main/install.sh | sh
```

That installs the CLI and the terminal UI into `~/.local/bin`. Choose what and where:

```sh
curl -fsSL https://raw.githubusercontent.com/LangerSword/docket/main/install.sh \
  | sh -s -- --components cli,tui,desktop --version 0.1.0 --prefix ~/.local
```

It downloads `SHA256SUMS` first and refuses any file whose digest does not match, before anything is
installed. It writes only under `--prefix`. `--dry-run` shows the plan; `--uninstall` removes what it
installed. Fish: `fish_add_path ~/.local/bin` if `~/.local/bin` is not on your `PATH`.

## Windows

**Portable (recommended):** download `docket-portable_<v>_windows_amd64.zip` and unzip it anywhere: a folder,
a USB stick, a network share. It holds `docket-desktop.exe` and `docket-tui.exe`; nothing is installed, no
administrator rights are needed and the registry is not touched. The file named `docket-portable` beside the
programs keeps profiles, the theme and the signed-record ledger in a `docket-data` folder next to them, and the
two programs share that ledger. Delete `docket-portable` to use your normal user folders instead. I recommend
this over an MSI or setup `.exe`: an unsigned installer triggers SmartScreen, and signing needs a paid
certificate.

The same marker works on any platform: put an empty file called `docket-portable` next to `docket-tui` or
`docket-desktop`, or set `DOCKET_PORTABLE=1`. `DOCKET_DESKTOP_HOME` and `DOCKET_LEDGER` still take precedence.

**Scripted:**

```powershell
irm https://raw.githubusercontent.com/LangerSword/docket/main/install.ps1 | iex
# the desktop app too, and put it on your PATH:
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/LangerSword/docket/main/install.ps1))) -Components tui,desktop -AddToPath
```

> `install.ps1` mirrors `install.sh`, which is tested. The PowerShell script has not been run on
> Windows yet. If it misbehaves, the zip archives above install by unzipping.

## Python

```sh
pipx install docket        # or: uv tool install docket
pip install docket
```

Until the package is on PyPI, install the wheel from a release:

```sh
pipx install https://github.com/LangerSword/docket/releases/download/v0.1.0/docket-0.1.0-py3-none-any.whl
```

The Python package is the CLI only. It has no dependencies. `docket install` adds the desktop app to the
application menu once `docket-desktop` is installed.

## The CLI as one file

```sh
curl -fLO https://github.com/LangerSword/docket/releases/download/v0.1.0/docket_0.1.0.pyz
chmod +x docket_0.1.0.pyz && ./docket_0.1.0.pyz --version
```

## Debian and Ubuntu

```sh
sudo apt install ./docket_0.1.0_amd64.deb ./docket-desktop_0.1.0_amd64.deb
```

`docket` needs Python 3.11 or newer (Debian 12, Ubuntu 24.04 and later have it). `docket-desktop` names the
glibc it was built against; the published packages are built on Ubuntu 22.04, so they install on Ubuntu 22.04 and
Debian 12 or newer.

## Fedora, RHEL, openSUSE

```sh
sudo dnf install ./docket-0.1.0-1.fc41.x86_64.rpm ./docket-desktop-0.1.0-1.fc41.x86_64.rpm
```

The `fc41` is where the package was assembled; the binaries inside are the same as in the archives and rpm
works out the glibc they need on its own.

## Arch Linux

The release includes a `PKGBUILD` (`docket-bin` and `docket-desktop-bin`) that fetches the release archives and
checks their SHA-256:

```sh
tar xzf packaging-manifests.tar.gz && cd packaging/arch && makepkg -si
```

Building from source is `make install` below, or the desktop app with `cargo install --path desktop-native`.

## Homebrew

`packaging-manifests.tar.gz` holds `homebrew/Formula/docket.rb` (CLI and terminal UI, macOS and Linux) and
`homebrew/Casks/docket-desktop.rb` (macOS). Put them in a tap repository you control (`homebrew-docket`):

```sh
brew tap langersword/docket
brew install docket
brew install --cask docket-desktop
```

> The tap repository does not exist yet, so those three lines work once someone has created it from the
> rendered files. The macOS desktop build is a plain executable, not a signed `.app`: the first launch from
> Finder needs a right-click and Open (from a terminal there is no prompt).

## Scoop

```powershell
tar -xzf packaging-manifests.tar.gz
scoop install .\packaging\scoop\docket-tui.json
```

Scoop manifests for `docket-tui` and `docket-desktop` are in `packaging-manifests.tar.gz` under `scoop/`; put
them in a bucket repository to make `scoop install docket-tui` work for everyone. winget manifests (`winget/`,
three files) are there too, ready for `winget validate` and a pull request to `microsoft/winget-pkgs`; they
have not been validated yet.

## Docker

```sh
docker run -p 8765:8765 ghcr.io/langersword/docket                 # the console API on :8765
docker run --rm ghcr.io/langersword/docket --version               # the CLI
docker run --rm -v "$PWD:/work" ghcr.io/langersword/docket gate    # the CLI on your docket.toml
```

One image, two jobs: with no arguments it serves the API; any other arguments are the `docket` command. It runs
as a non-root user. The API refuses private and link-local Flagsmith addresses unless
`DOCKET_ALLOW_PRIVATE_TARGETS=1`, so a Flagsmith on `localhost` needs that variable (on a machine you trust).
Build it yourself with `make docker`.

## GitHub Action

```yaml
- uses: LangerSword/docket/action@v0.1.0
  with:
    base: https://flagsmith.example.com
    token: ${{ secrets.FLAGSMITH_TOKEN }}
    env: ${{ vars.FLAGSMITH_ENV }}
    experiment: "42"
```

## From source

```sh
git clone https://github.com/LangerSword/docket && cd docket
make install                              # needs Go 1.24+, Rust, Python 3.11+; installs under ~/.local
make install PREFIX=/usr DESTDIR=/tmp/pkgroot    # what a distro package build uses
```

Or one piece at a time:

```sh
make tui        # build/docket-tui
make native     # desktop-native/target/release/docket-desktop
make pyz        # build/docket_<v>.pyz
go install github.com/LangerSword/docket/tui@main        # the terminal UI only (reports version "dev")
cargo install --path desktop-native                      # the desktop app only
```

`make dist` builds every artifact this machine can, into `dist/release`; `make dist-check` verifies them.

## Verify what you downloaded

```sh
sha256sum -c --ignore-missing SHA256SUMS            # macOS: shasum -a 256 -c SHA256SUMS
gh attestation verify docket-tui_0.1.0_linux_amd64.tar.gz --repo LangerSword/docket
```

The first proves the file is the one the release lists; the second proves GitHub Actions built it from this
repository. Archives and packages are byte-for-byte reproducible from the same source, so you can also rebuild
and compare (`make dist`).

## Check an installation

```sh
docket doctor
```

```
docket 0.1.0   python 3.12.13   Linux x86_64
  cli      /home/you/.local/bin/docket
  tui      /home/you/.local/bin/docket-tui   docket-tui 0.1.0
  desktop  /home/you/.local/bin/docket-desktop   docket-desktop 0.1.0
  menu     /home/you/.local/share/applications/in.langersword.Docket.desktop
  ...
```

It says plainly when a program is an older build that predates `--version` (including the old webview
desktop app, which installs as `docket-desktop-webview` now so it can no longer shadow the native one). It
names environment variables but never prints a value.

## Troubleshooting

- **`docket-desktop: version GLIBC_2.xx not found`**: it was built on a newer Linux than yours. Use the
  published release (built on Ubuntu 22.04), not a binary built on a rolling distribution.
- **The desktop window does not open over SSH or in a container**: it needs a display and an OpenGL or EGL
  library. `docket-desktop --version` works anywhere and tells you the binary itself is fine.
- **`docket: the terminal UI is not installed`**: `docket tui` hands off to `docket-tui`; install it, or put its
  directory on your `PATH`.
- **Updating** is installing again; the install script and the packages replace what they put there.

## Uninstall

| Installed with | Remove with |
| --- | --- |
| install script | `install.sh --uninstall` (same `--prefix`) |
| `.deb` / `.rpm` | `sudo apt remove docket docket-desktop` / `sudo dnf remove docket docket-desktop` |
| Arch | `sudo pacman -R docket-bin docket-desktop-bin` |
| `make install` | `make uninstall` (same `PREFIX`) |
| pipx / uv | `pipx uninstall docket` / `uv tool uninstall docket` |
| the menu entry | `docket install --uninstall` |

Your profiles (`~/.config/docket/config.json`) and the signed-record ledger
(`~/.local/share/docket/ledger.jsonl`) are never removed by any of these.
