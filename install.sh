#!/bin/sh
# Docket installer: the CLI, the terminal UI and the desktop app, from a GitHub release.
#
#   curl -fsSL https://raw.githubusercontent.com/LangerSword/docket/main/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --components cli,tui,desktop --version 0.1.0
#
# Every download is checked against the release's SHA256SUMS before anything is installed, and
# nothing is written outside --prefix. Read it first if you like: it is one short file.
set -eu

REPO="${DOCKET_REPO:-LangerSword/docket}"
VERSION="${DOCKET_VERSION:-}"
PREFIX="${DOCKET_PREFIX:-$HOME/.local}"
COMPONENTS="${DOCKET_COMPONENTS:-cli,tui}"
BASE_URL="${DOCKET_BASE_URL:-}"
DRY_RUN=0
UNINSTALL=0

say() { printf '%s\n' "$*"; }
die() { printf 'docket install: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<EOF
Install Docket from a GitHub release.

usage: install.sh [options]

  --components LIST  any of cli, tui, desktop, comma separated   (default: cli,tui)
  --version X.Y.Z    release to install                           (default: the latest)
  --prefix DIR       install under DIR/bin                        (default: \$HOME/.local)
  --base-url URL     fetch release files from URL instead of GitHub (https, or loopback for tests)
  --dry-run          show what would be installed and stop
  --uninstall        remove what this script installed
  -h, --help         this text

cli      the docket command (one file; needs Python 3.11 or newer)
tui      docket-tui, the terminal release room
desktop  docket-desktop, the native window (Linux and macOS)
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --components) [ $# -ge 2 ] || die "--components needs a value"; COMPONENTS="$2"; shift 2 ;;
    --version)    [ $# -ge 2 ] || die "--version needs a value"; VERSION="$2"; shift 2 ;;
    --prefix)     [ $# -ge 2 ] || die "--prefix needs a value"; PREFIX="$2"; shift 2 ;;
    --base-url)   [ $# -ge 2 ] || die "--base-url needs a value"; BASE_URL="$2"; shift 2 ;;
    --dry-run)    DRY_RUN=1; shift ;;
    --uninstall)  UNINSTALL=1; shift ;;
    -h|--help)    usage; exit 0 ;;
    *) usage >&2; die "unknown option: $1" ;;
  esac
done

VERSION="${VERSION#v}"
BIN="$PREFIX/bin"
APPS="$PREFIX/share/applications"
ICONS="$PREFIX/share/icons/hicolor/512x512/apps"

case "$COMPONENTS" in
  *[!a-z,]*|"") die "--components takes cli, tui and desktop, comma separated" ;;
esac
for c in $(printf '%s' "$COMPONENTS" | tr ',' ' '); do
  case "$c" in cli|tui|desktop) ;; *) die "unknown component: $c (use cli, tui, desktop)" ;; esac
done

if [ "$UNINSTALL" -eq 1 ]; then
  for f in "$BIN/docket" "$BIN/docket-tui" "$BIN/docket-desktop" \
           "$APPS/in.langersword.Docket.desktop" "$ICONS/in.langersword.Docket.png"; do
    if [ -e "$f" ]; then
      if [ "$DRY_RUN" -eq 1 ]; then say "would remove $f"; else rm -f "$f"; say "removed $f"; fi
    fi
  done
  exit 0
fi

OS="$(uname -s)"
case "$OS" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  MINGW*|MSYS*|CYGWIN*) die "on Windows use install.ps1: irm https://raw.githubusercontent.com/$REPO/main/install.ps1 | iex" ;;
  *) die "unsupported operating system: $OS" ;;
esac
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported CPU: $ARCH" ;;
esac

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL --retry 3 --connect-timeout 20 -o "$2" "$1"; }
  fetch_text() { curl -fsSL --retry 3 --connect-timeout 20 "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
  fetch_text() { wget -q -O - "$1"; }
else
  die "need curl or wget"
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | cut -d ' ' -f 1; }
elif command -v shasum >/dev/null 2>&1; then
  sha() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
else
  die "need sha256sum or shasum to verify downloads"
fi

if [ -z "$VERSION" ]; then
  [ -z "$BASE_URL" ] || die "--base-url needs --version too"
  VERSION="$(fetch_text "https://api.github.com/repos/$REPO/releases/latest" \
    | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)"
  [ -n "$VERSION" ] || die "could not find the latest release of $REPO; pass --version X.Y.Z"
fi
case "$VERSION" in *[!0-9A-Za-z.+-]*) die "odd version: $VERSION" ;; esac

if [ -z "$BASE_URL" ]; then
  BASE_URL="https://github.com/$REPO/releases/download/v$VERSION"
else
  # A custom location is for mirrors and tests. Plain http is only allowed to this machine.
  case "$BASE_URL" in
    https://*|file://*|http://127.0.0.1*|http://localhost*|http://\[::1\]*) ;;
    *) die "--base-url must be https (http is allowed only to localhost)" ;;
  esac
fi
BASE_URL="${BASE_URL%/}"

say "docket $VERSION for $OS/$ARCH, into $BIN"
say "components: $COMPONENTS"
if [ "$DRY_RUN" -eq 1 ]; then
  say "would download from $BASE_URL:"
  for c in $(printf '%s' "$COMPONENTS" | tr ',' ' '); do
    case "$c" in
      cli)     say "  docket_$VERSION.pyz" ;;
      tui)     say "  docket-tui_${VERSION}_${OS}_${ARCH}.tar.gz" ;;
      desktop) say "  docket-desktop_${VERSION}_${OS}_${ARCH}.tar.gz" ;;
    esac
  done
  say "  SHA256SUMS"
  exit 0
fi

TMP="$(mktemp -d "${TMPDIR:-/tmp}/docket-install.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT INT TERM

fetch "$BASE_URL/SHA256SUMS" "$TMP/SHA256SUMS" || die "cannot download $BASE_URL/SHA256SUMS (is $VERSION a release?)"

# download FILE: fetch, then refuse anything whose digest is not the one the release published.
# sh has no `local`, so every variable here has a dl_ prefix: a plain `name` would overwrite the
# caller's own.
download() {
  dl_file="$1"
  fetch "$BASE_URL/$dl_file" "$TMP/$dl_file" || die "cannot download $dl_file"
  dl_want="$(grep "  $dl_file\$" "$TMP/SHA256SUMS" | cut -d ' ' -f 1 | head -n 1)"
  [ -n "$dl_want" ] || die "$dl_file is not listed in SHA256SUMS"
  dl_got="$(sha "$TMP/$dl_file")"
  [ "$dl_want" = "$dl_got" ] || die "checksum mismatch for $dl_file (wanted $dl_want, got $dl_got); nothing was installed"
  say "  verified $dl_file"
}

mkdir -p "$BIN"
for c in $(printf '%s' "$COMPONENTS" | tr ',' ' '); do
  # Say so when something is already there: an older build, or the old webview desktop app that
  # used to install as docket-desktop. It is replaced, and --uninstall will remove the new one.
  case "$c" in cli) existing=docket ;; tui) existing=docket-tui ;; *) existing=docket-desktop ;; esac
  [ -e "$BIN/$existing" ] && say "  replacing the existing $BIN/$existing"
  case "$c" in
    cli)
      download "docket_$VERSION.pyz"
      install -m 755 "$TMP/docket_$VERSION.pyz" "$BIN/docket"
      ;;
    tui)
      name="docket-tui_${VERSION}_${OS}_${ARCH}"
      download "$name.tar.gz"
      tar -xzf "$TMP/$name.tar.gz" -C "$TMP"
      install -m 755 "$TMP/$name/docket-tui" "$BIN/docket-tui"
      ;;
    desktop)
      name="docket-desktop_${VERSION}_${OS}_${ARCH}"
      download "$name.tar.gz"
      tar -xzf "$TMP/$name.tar.gz" -C "$TMP"
      install -m 755 "$TMP/$name/docket-desktop" "$BIN/docket-desktop"
      if [ "$OS" = linux ] && [ -f "$TMP/$name/in.langersword.Docket.desktop" ]; then
        mkdir -p "$APPS" "$ICONS"
        sed "s|^Exec=.*|Exec=$BIN/docket-desktop|" "$TMP/$name/in.langersword.Docket.desktop" \
          > "$APPS/in.langersword.Docket.desktop"
        install -m 644 "$TMP/$name/in.langersword.Docket.png" "$ICONS/in.langersword.Docket.png"
        if command -v update-desktop-database >/dev/null 2>&1; then
          update-desktop-database "$APPS" >/dev/null 2>&1 || true
        fi
      fi
      ;;
  esac
done

say ""
say "installed:"
for f in docket docket-tui docket-desktop; do
  [ -x "$BIN/$f" ] && say "  $BIN/$f   $("$BIN/$f" --version 2>/dev/null | head -n 1)"
done
case ":$PATH:" in
  *":$BIN:"*) ;;
  *) say ""
     say "$BIN is not on your PATH. Add it:"
     say "  bash/zsh:  export PATH=\"$BIN:\$PATH\""
     say "  fish:      fish_add_path $BIN" ;;
esac
