#!/bin/sh
# Build the two RPMs from a release directory, in a Fedora container so the host needs no RPM tooling.
#
#   python3 scripts/release.py build      # first: makes dist/release
#   packaging/rpm/build.sh                # then: dist/rpm/docket-*.rpm and docket-desktop-*.rpm
#
# usage: build.sh [release-dir]
set -eu

root="$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)"
rel="${1:-$root/dist/release}"
out="$root/dist/rpm"
version="$(tr -d '[:space:]' < "$root/VERSION")"
case "$(uname -m)" in
  x86_64)  arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) echo "build.sh: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/SOURCES" "$out"

# Verify the archives against SHA256SUMS before they go into a package.
(cd "$rel" && grep -E "docket-(tui|desktop)_${version}_linux_${arch}\.tar\.gz|docket_${version}\.pyz" SHA256SUMS | sha256sum -c -) >&2

tar -xzf "$rel/docket-tui_${version}_linux_${arch}.tar.gz" -C "$stage"
tar -xzf "$rel/docket-desktop_${version}_linux_${arch}.tar.gz" -C "$stage"
cp "$rel/docket_${version}.pyz" "$stage/SOURCES/docket.pyz"
cp "$stage/docket-tui_${version}_linux_${arch}/docket-tui" "$stage/SOURCES/docket-tui"
d="$stage/docket-desktop_${version}_linux_${arch}"
cp "$d/docket-desktop" "$d/in.langersword.Docket.desktop" "$d/in.langersword.Docket.png" "$d/LICENSE" "$stage/SOURCES/"

docker run --rm \
  -v "$stage:/work" \
  -v "$root/packaging/rpm:/spec:ro" \
  fedora:41 \
  bash -c "dnf install -y rpm-build >/dev/null 2>&1 && rpmbuild -bb --define '_topdir /work' --define 'pkgver $version' /spec/docket.spec; chown -R $(id -u):$(id -g) /work" >&2

find "$stage/RPMS" -name '*.rpm' -exec cp {} "$out/" \;
ls -1 "$out"
