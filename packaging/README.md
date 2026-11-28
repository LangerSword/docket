# Linux packages

Docket ships the same desktop binary in several Linux containers. Build the
binary first:

```sh
cd desktop
npm install
npm run build
npm run tauri build -- --no-bundle
```

## Arch, local package

```sh
cd packaging/arch
makepkg -f --nodeps
sudo pacman -U docket-desktop-0.1.0-1-x86_64.pkg.tar.zst
```

The package installs `/usr/bin/docket-desktop`, a desktop entry under
`/usr/share/applications`, the 512px icon and the MIT licence. `--nodeps` is
only for a test machine that already has WebKitGTK; the package metadata still
declares `webkit2gtk-4.1`, `gtk3`, `glib2`, `libsoup3` and `gcc-libs`.

## RPM

The RPM build runs `rpmbuild` in a Fedora container, so the host does not need
RPM tooling:

```sh
./packaging/rpm/build.sh
# dist/rpm/docket-desktop-0.1.0-1.fc41.x86_64.rpm
sudo dnf install dist/rpm/docket-desktop-0.1.0-1.fc41.x86_64.rpm
```

## Debian and AppImage

```sh
cd desktop
npm run tauri build -- --bundles deb,appimage
```

Outputs land in `desktop/src-tauri/target/release/bundle/`. The AppImage is
convenient for a quick test but the `.deb`, `.rpm` and Arch package are the
supported integrations because they own the desktop file and icon.

## User-local install without root

```sh
./install-desktop.sh
```

This writes `~/.local/bin/docket-desktop`, the icon and a
`~/.local/share/applications/docket-desktop.desktop` entry, then refreshes the
desktop and icon caches when those tools are present.