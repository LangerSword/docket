#!/bin/sh
set -eu

root="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
bin="$root/desktop/src-tauri/target/release/docket-desktop"
desktop_src="$root/packaging/linux/in.langersword.Docket.desktop"
icon_src="$root/desktop/src-tauri/icons/icon.png"
data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
bin_home="$HOME/.local/bin"
apps="$data_home/applications"
icons="$data_home/icons/hicolor/512x512/apps"

if [ ! -x "$bin" ]; then
  printf '%s\n' "docket-desktop is not built at $bin" >&2
  printf '%s\n' "Build it first:" >&2
  printf '%s\n' "  cd \"$root/desktop\" && npm install && npm run tauri build -- --no-bundle" >&2
  exit 1
fi

mkdir -p "$bin_home" "$apps" "$icons"
install -Dm755 "$bin" "$bin_home/docket-desktop-webview"
sed -e 's|^Exec=.*|Exec=docket-desktop-webview|' -e 's|^Icon=.*|Icon=docket-desktop-webview|' -e 's|^Name=.*|Name=Docket (webview)|' -e 's|^StartupWMClass=.*|StartupWMClass=Docket|' "$desktop_src" > "$apps/docket-desktop-webview.desktop"
install -Dm644 "$icon_src" "$icons/docket-desktop-webview.png"

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$apps" >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q "$data_home/icons/hicolor" >/dev/null 2>&1 || true
fi

printf '%s\n' "Installed:"
printf '%s\n' "  $bin_home/docket-desktop"
printf '%s\n' "  $apps/docket-desktop-webview.desktop"
printf '%s\n' "  $icons/docket-desktop-webview.png"
printf '%s\n' "Launch from a terminal with: docket-app"