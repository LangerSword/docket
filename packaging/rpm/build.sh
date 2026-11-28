#!/bin/sh
set -eu

root="$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)"
out="$root/dist/rpm"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

mkdir -p "$stage/SOURCES" "$out"
cp "$root/desktop/src-tauri/target/release/docket-desktop" "$stage/SOURCES/docket-desktop"
cp "$root/packaging/arch/docket-desktop.desktop" "$stage/SOURCES/docket-desktop.desktop"
cp "$root/desktop/src-tauri/icons/icon.png" "$stage/SOURCES/docket-desktop.png"
cp "$root/LICENSE" "$stage/SOURCES/LICENSE"

docker run --rm \
  -v "$stage:/work" \
  -v "$root/packaging/rpm:/spec:ro" \
  fedora:41 \
  bash -lc 'dnf install -y rpm-build >/dev/null && rpmbuild -bb --define "_topdir /work" /spec/docket-desktop.spec'

cp "$stage/RPMS/x86_64/"*.rpm "$out/"
echo "RPM written to $out"