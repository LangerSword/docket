#!/usr/bin/env python3
"""Build, check and describe a Docket release. Standard library only.

    release.py build    build every artifact this machine can make into dist/release
    release.py verify   check SHA256SUMS and look inside every archive and package
    release.py render   fill the Homebrew, Scoop and winget templates from SHA256SUMS

The same script runs on a laptop and in CI, so what CI publishes is what you can build and inspect
yourself. Nothing here signs or uploads anything.

Artifacts (VERSION is read from the VERSION file):

    docket-tui_<v>_<os>_<arch>.tar.gz|zip        the terminal UI, six platforms (Go cross-compiles)
    docket-desktop_<v>_<os>_<arch>.tar.gz|zip    the native desktop app, for the platform it is built on
    docket-portable_<v>_windows_amd64.zip        both programs and a marker: unzip anywhere, data stays beside them
    docket_<v>.pyz                               the CLI as one file, runs on any Python 3.11+
    docket-<v>-py3-none-any.whl, docket-<v>.tar.gz   the CLI as a Python package
    docket_<v>_<arch>.deb, docket-desktop_<v>_<arch>.deb   Debian and Ubuntu
    SHA256SUMS
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import json
import os
import platform
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import zipapp
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
VERSION = (ROOT / "VERSION").read_text().strip()
DIST = ROOT / "dist" / "release"

TUI_TARGETS = [
    ("linux", "amd64"), ("linux", "arm64"),
    ("darwin", "amd64"), ("darwin", "arm64"),
    ("windows", "amd64"), ("windows", "arm64"),
]
# The platforms the desktop app is published for (one archive each, built on that platform).
DESKTOP_TARGETS = [("linux", "amd64"), ("linux", "arm64"), ("darwin", "amd64"), ("darwin", "arm64"), ("windows", "amd64")]
RUST_TRIPLES = {
    ("linux", "amd64"): "x86_64-unknown-linux-gnu",
    ("linux", "arm64"): "aarch64-unknown-linux-gnu",
    ("darwin", "amd64"): "x86_64-apple-darwin",
    ("darwin", "arm64"): "aarch64-apple-darwin",
    ("windows", "amd64"): "x86_64-pc-windows-msvc",
    ("windows", "arm64"): "aarch64-pc-windows-msvc",
}
HOMEPAGE = "https://langersword.github.io/docket/"
REPO = "LangerSword/docket"
MAINTAINER = "Lakshaya Sharma <lakshya@langersword.in>"

# `ldd` on the built binary shows only libc and libgcc; winit and glow load the display and GL libraries
# with dlopen. xkbcommon and a GL library are needed on every desktop, X11 or Wayland; the rest depend on
# which one the session uses.
DEB_DESKTOP_DEPENDS = "libc6 (>= 2.31), libgcc-s1, libxkbcommon0, libgl1 | libegl1"
DEB_DESKTOP_RECOMMENDS = "libwayland-client0, libx11-6, libxcursor1, libxi6, docket"


def min_glibc(binary: Path) -> str | None:
    """The newest glibc symbol version a binary asks for, which is the oldest glibc it can run on.

    A binary built on a rolling distro silently needs that distro's glibc: one built here needed
    2.43 and would not start on Debian stable. Declaring the true floor in the package turns a
    crash at launch into a refusal at install. Statically linked programs return None."""
    versions = {tuple(int(part) for part in v.decode().split("."))
                for v in re.findall(rb"GLIBC_(\d+(?:\.\d+)+)", binary.read_bytes())}
    return ".".join(str(n) for n in max(versions)) if versions else None


def host() -> tuple[str, str]:
    system = {"Linux": "linux", "Darwin": "darwin", "Windows": "windows"}.get(platform.system(), platform.system().lower())
    machine = platform.machine().lower()
    arch = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(machine, machine)
    return system, arch


def run(cmd: list[str], **kwargs) -> None:
    print("+", " ".join(str(c) for c in cmd), flush=True)
    subprocess.run(cmd, check=True, **kwargs)


def find_tool(name: str, extra: tuple[str, ...] = ()) -> str | None:
    found = shutil.which(name)
    if found:
        return found
    for directory in extra:
        candidate = Path(directory).expanduser() / name
        if candidate.is_file():
            return str(candidate)
    return None


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for block in iter(lambda: handle.read(1 << 20), b""):
            digest.update(block)
    return digest.hexdigest()


# ---- archives ------------------------------------------------------------------------------------------

def _tar_filter(info: tarfile.TarInfo) -> tarfile.TarInfo:
    """Same bytes on every build: no owner, no clock, fixed modes."""
    info.uid = info.gid = 0
    info.uname = info.gname = "root"
    info.mtime = int(os.environ.get("SOURCE_DATE_EPOCH", "0"))
    info.mode = 0o755 if (info.isdir() or info.mode & 0o111) else 0o644
    return info


def make_archive(name: str, files: dict[str, Path], windows: bool, out: Path) -> Path:
    """Archive `files` (name inside -> source path) under a top directory called `name`."""
    if windows:
        target = out / f"{name}.zip"
        with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as zf:
            for inside, source in sorted(files.items()):
                info = zipfile.ZipInfo(f"{name}/{inside}", date_time=(1980, 1, 1, 0, 0, 0))
                info.external_attr = (0o755 if source.stat().st_mode & 0o111 else 0o644) << 16
                info.compress_type = zipfile.ZIP_DEFLATED
                zf.writestr(info, source.read_bytes())
        return target
    target = out / f"{name}.tar.gz"
    with target.open("wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb", mtime=0) as gz, \
            tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
        for inside, source in sorted(files.items()):
            tar.add(source, arcname=f"{name}/{inside}", filter=_tar_filter)
    return target


def readme_txt(program: str, description: str) -> str:
    return (
        f"{program} {VERSION}\n{description}\n\n"
        f"Install: copy the program somewhere on your PATH.\n"
        f"More: {HOMEPAGE}\nSource and issues: https://github.com/{REPO}\n"
    )


# ---- the programs --------------------------------------------------------------------------------------

def go_binary() -> str:
    go = find_tool("go", ("~/tools/go/bin", "/usr/local/go/bin"))
    if not go:
        raise SystemExit("release.py: Go is needed to build docket-tui (set PATH, or install Go)")
    return go


def build_tui(goos: str, goarch: str, out: Path, stage: Path) -> Path:
    exe = "docket-tui.exe" if goos == "windows" else "docket-tui"
    binary = stage / f"tui-{goos}-{goarch}" / exe
    binary.parent.mkdir(parents=True)
    env = dict(os.environ, GOOS=goos, GOARCH=goarch, CGO_ENABLED="0")
    run([go_binary(), "build", "-trimpath", "-ldflags", f"-s -w -X main.version={VERSION}", "-o", str(binary), "."],
        cwd=ROOT / "tui", env=env)
    readme = binary.parent / "README.txt"
    readme.write_text(readme_txt("docket-tui", "The Docket terminal release room."))
    return make_archive(f"docket-tui_{VERSION}_{goos}_{goarch}",
                        {exe: binary, "LICENSE": ROOT / "LICENSE", "README.txt": readme}, goos == "windows", out)


def desktop_files(goos: str, binary: Path, stage: Path) -> dict[str, Path]:
    exe = "docket-desktop.exe" if goos == "windows" else "docket-desktop"
    readme = stage / "desktop-README.txt"
    readme.write_text(readme_txt("docket-desktop", "The Docket native desktop release room."))
    files = {exe: binary, "LICENSE": ROOT / "LICENSE", "README.txt": readme}
    if goos == "linux":
        files["in.langersword.Docket.desktop"] = ROOT / "packaging" / "linux" / "in.langersword.Docket.desktop"
        files["in.langersword.Docket.png"] = ROOT / "desktop-native" / "assets" / "icon.png"
    return files


def build_desktop(out: Path, stage: Path) -> Path | None:
    goos, goarch = host()
    cargo = find_tool("cargo", ("~/.cargo/bin",))
    if not cargo:
        print("release.py: cargo not found, skipping docket-desktop")
        return None
    run([cargo, "build", "--release", "--locked", "--manifest-path", str(ROOT / "desktop-native" / "Cargo.toml")])
    exe = "docket-desktop.exe" if goos == "windows" else "docket-desktop"
    binary = ROOT / "desktop-native" / "target" / "release" / exe
    return make_archive(f"docket-desktop_{VERSION}_{goos}_{goarch}", desktop_files(goos, binary, stage),
                        goos == "windows", out)


def build_pyz(out: Path, stage: Path) -> Path:
    """The CLI as one executable file. It needs only a Python 3.11+ on the machine."""
    source = stage / "pyz"
    shutil.copytree(ROOT / "docket", source / "docket", ignore=shutil.ignore_patterns("__pycache__", "*.pyc"))
    # zipapp writes its own __main__.py stamped with the current time, which alone makes two builds
    # differ. Write it here instead, so it is pinned with everything else.
    (source / "__main__.py").write_text("import sys\n\nfrom docket.cli import main\n\nsys.exit(main())\n")
    # A zip records each file's mtime, so two runners would build two different files from the same
    # source. Pin every timestamp (1980-01-01, the earliest a zip can hold) and the bytes are the same.
    for path in [source, *source.rglob("*")]:
        os.utime(path, (315532800, 315532800))
    target = out / f"docket_{VERSION}.pyz"
    zipapp.create_archive(source, target, interpreter="/usr/bin/env python3", compressed=True)
    target.chmod(0o755)
    return target


def build_python(out: Path) -> list[Path]:
    """Wheel and sdist, built in a throwaway directory so the working tree stays clean."""
    uv = find_tool("uv")
    build_dir = Path(tempfile.mkdtemp(prefix="docket-build-"))
    try:
        if uv:
            run([uv, "build", "--out-dir", str(build_dir), str(ROOT)])
        else:
            run([sys.executable, "-m", "build", "--outdir", str(build_dir), str(ROOT)])
        # The build tool also leaves files of its own (uv writes a .gitignore); only the two
        # distributions belong in a release.
        built = sorted(p for p in build_dir.iterdir() if p.name.endswith((".whl", ".tar.gz")))
        for artifact in built:
            shutil.copy2(artifact, out / artifact.name)
        return [out / artifact.name for artifact in built]
    finally:
        shutil.rmtree(build_dir, ignore_errors=True)


# ---- .deb, written by hand --------------------------------------------------------------------------------

def _ar_member(name: str, data: bytes) -> bytes:
    header = f"{name:<16}{0:<12}{0:<6}{0:<6}{'100644':<8}{len(data):<10}`\n".encode()
    body = header + data
    return body + (b"\n" if len(data) % 2 else b"")


def _tar_bytes(entries: list[tuple[str, bytes | None, int]]) -> bytes:
    """A gzip'd tar of (path, content or None for a directory, mode), owned by root, time zero."""
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.GNU_FORMAT) as tar:
        for path, content, mode in entries:
            info = tarfile.TarInfo(path)
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            info.mtime = 0
            info.mode = mode
            if content is None:
                info.type = tarfile.DIRTYPE
                tar.addfile(info)
            else:
                info.size = len(content)
                tar.addfile(info, io.BytesIO(content))
    gz = io.BytesIO()
    with gzip.GzipFile(fileobj=gz, mode="wb", mtime=0) as handle:
        handle.write(raw.getvalue())
    return gz.getvalue()


def write_deb(path: Path, control: dict[str, str], payload: dict[str, tuple[bytes, int]]) -> Path:
    """payload maps an install path such as usr/bin/docket to (content, mode)."""
    directories: set[str] = set()
    for install in payload:
        parts = install.split("/")[:-1]
        for i in range(1, len(parts) + 1):
            directories.add("/".join(parts[:i]))
    data_entries: list[tuple[str, bytes | None, int]] = [(f"./{d}/", None, 0o755) for d in sorted(directories)]
    data_entries += [(f"./{p}", content, mode) for p, (content, mode) in sorted(payload.items())]
    installed_kb = max(1, sum(len(c) for c, _ in payload.values()) // 1024)
    fields = dict(control, **{"Installed-Size": str(installed_kb)})
    # A blank line in a control file ends the paragraph, so dpkg would read what follows as a second
    # package. No value may end in a newline, and Description conventionally comes last.
    order = [k for k in fields if k != "Description"] + (["Description"] if "Description" in fields else [])
    control_text = "".join(f"{k}: {fields[k].rstrip(chr(10))}\n" for k in order)
    md5sums = "".join(f"{hashlib.md5(c).hexdigest()}  {p}\n" for p, (c, _) in sorted(payload.items()))
    control_tar = _tar_bytes([("./", None, 0o755), ("./control", control_text.encode(), 0o644),
                              ("./md5sums", md5sums.encode(), 0o644)])
    deb = b"!<arch>\n" + _ar_member("debian-binary", b"2.0\n") + _ar_member("control.tar.gz", control_tar) \
        + _ar_member("data.tar.gz", _tar_bytes(data_entries))
    path.write_bytes(deb)
    return path


def build_debs(out: Path, arch: str, tui_binary: Path | None, desktop_binary: Path | None, pyz: Path) -> list[Path]:
    common = {"Version": VERSION, "Section": "devel", "Priority": "optional", "Maintainer": MAINTAINER,
              "Homepage": HOMEPAGE}
    built: list[Path] = []
    # `docket` is the CLI and the terminal UI: the part a CI machine or a server needs.
    payload: dict[str, tuple[bytes, int]] = {
        "usr/bin/docket": (pyz.read_bytes(), 0o755),
        "usr/share/doc/docket/copyright": ((ROOT / "LICENSE").read_bytes(), 0o644),
    }
    if tui_binary:
        payload["usr/bin/docket-tui"] = (tui_binary.read_bytes(), 0o755)
    built.append(write_deb(out / f"docket_{VERSION}_{arch}.deb", dict(
        common, Package="docket", Architecture=arch, Depends="python3 (>= 3.11)",
        Description="Release decisions for Flagsmith experiments\n The docket command, and its terminal release room.\n"
                    " Audits experiment wiring, gates a release on its statistics, signs the decision."), payload))
    if desktop_binary:
        payload = {
            "usr/bin/docket-desktop": (desktop_binary.read_bytes(), 0o755),
            "usr/share/applications/in.langersword.Docket.desktop":
                ((ROOT / "packaging" / "linux" / "in.langersword.Docket.desktop").read_bytes(), 0o644),
            "usr/share/icons/hicolor/512x512/apps/in.langersword.Docket.png":
                ((ROOT / "desktop-native" / "assets" / "icon.png").read_bytes(), 0o644),
            "usr/share/doc/docket-desktop/copyright": ((ROOT / "LICENSE").read_bytes(), 0o644),
        }
        floor = min_glibc(desktop_binary)
        depends = DEB_DESKTOP_DEPENDS.replace("libc6 (>= 2.31)", f"libc6 (>= {floor or '2.31'})")
        built.append(write_deb(out / f"docket-desktop_{VERSION}_{arch}.deb", dict(
            common, Package="docket-desktop", Architecture=arch, Depends=depends,
            Recommends=DEB_DESKTOP_RECOMMENDS,
            Description="Docket release room as a native desktop window\n A native window for the Docket release room: "
                        "experiments, audit, signed records.\n"), payload))
    return built


def _extract_member(archive: Path, member: str, dest: Path) -> Path:
    with tarfile.open(archive) as tar:
        info = tar.getmember(member)
        data = tar.extractfile(info).read()  # type: ignore[union-attr]
    dest.write_bytes(data)
    dest.chmod(0o755)
    return dest


def cmd_debs(args: argparse.Namespace) -> int:
    """Build the .deb files from the archives already in a release directory, so a package holds the
    very bytes of the archive next to it. One pair per architecture that has a terminal UI archive."""
    dist = Path(args.dist).resolve()
    pyz = dist / f"docket_{VERSION}.pyz"
    if not pyz.is_file():
        raise SystemExit(f"debs: {pyz.name} is not in {dist}")
    stage = Path(tempfile.mkdtemp(prefix="docket-debs-"))
    made: list[Path] = []
    try:
        for arch in ("amd64", "arm64"):
            tui_archive = dist / f"docket-tui_{VERSION}_linux_{arch}.tar.gz"
            if not tui_archive.is_file():
                continue
            top = tui_archive.name.removesuffix(".tar.gz")
            tui = _extract_member(tui_archive, f"{top}/docket-tui", stage / f"tui-{arch}")
            desktop = None
            desktop_archive = dist / f"docket-desktop_{VERSION}_linux_{arch}.tar.gz"
            if desktop_archive.is_file():
                dtop = desktop_archive.name.removesuffix(".tar.gz")
                desktop = _extract_member(desktop_archive, f"{dtop}/docket-desktop", stage / f"desktop-{arch}")
            made += build_debs(dist, arch, tui, desktop, pyz)
    finally:
        shutil.rmtree(stage, ignore_errors=True)
    for deb in made:
        print("wrote", deb.name)
    return 0 if made else 1


PORTABLE_README = """Docket {version}, portable

Unzip this folder anywhere: a USB stick, a network share, your desktop. Nothing is installed, no
administrator rights are needed and the registry is not touched.

  docket-desktop.exe   the native window
  docket-tui.exe       the terminal release room (run it from a terminal)

The file named docket-portable beside the programs switches portable mode on. Profiles, the theme
and the signed-record ledger are kept in the docket-data folder next to them, and the two programs
share that ledger. Delete docket-portable to use your normal user folders instead. Tokens and signing
keys are never written anywhere.

More: {homepage}
Source and issues: https://github.com/{repo}
"""


def _zip_member(archive: Path, member: str) -> bytes:
    with zipfile.ZipFile(archive) as zf:
        return zf.read(member)


def cmd_portable(args: argparse.Namespace) -> int:
    """One zip with both Windows programs and the portable marker, built from the published archives."""
    dist = Path(args.dist).resolve()
    goos, goarch = "windows", "amd64"
    tui = dist / f"docket-tui_{VERSION}_{goos}_{goarch}.zip"
    desktop = dist / f"docket-desktop_{VERSION}_{goos}_{goarch}.zip"
    missing = [p.name for p in (tui, desktop) if not p.is_file()]
    if missing:
        raise SystemExit(f"portable: {', '.join(missing)} not in {dist}")
    name = f"docket-portable_{VERSION}_{goos}_{goarch}"
    stage = Path(tempfile.mkdtemp(prefix="docket-portable-"))
    try:
        files: dict[str, Path] = {}
        for inside, archive, member in (("docket-tui.exe", tui, f"{tui.stem}/docket-tui.exe"),
                                        ("docket-desktop.exe", desktop, f"{desktop.stem}/docket-desktop.exe")):
            target = stage / inside
            target.write_bytes(_zip_member(archive, member))
            target.chmod(0o755)
            files[inside] = target
        marker = stage / "docket-portable"
        marker.write_text("Docket portable mode: data lives in docket-data beside the programs. Delete this file to turn it off.\n")
        readme = stage / "README.txt"
        readme.write_text(PORTABLE_README.format(version=VERSION, homepage=HOMEPAGE, repo=REPO))
        files.update({"docket-portable": marker, "README.txt": readme, "LICENSE": ROOT / "LICENSE"})
        out = make_archive(name, files, True, dist)
    finally:
        shutil.rmtree(stage, ignore_errors=True)
    print("wrote", out.name)
    return 0


def cmd_pyz(args: argparse.Namespace) -> int:
    out = Path(args.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    stage = Path(tempfile.mkdtemp(prefix="docket-pyz-"))
    try:
        print(build_pyz(out, stage))
    finally:
        shutil.rmtree(stage, ignore_errors=True)
    return 0


def cmd_sums(args: argparse.Namespace) -> int:
    target = write_sums(Path(args.dir).resolve())
    print(f"wrote {target} ({len(target.read_text().splitlines())} files)")
    return 0


# ---- checksums and verification ----------------------------------------------------------------------------

def write_sums(out: Path) -> Path:
    lines = [f"{sha256(p)}  {p.name}" for p in sorted(out.iterdir())
             if p.is_file() and p.name != "SHA256SUMS" and not p.name.startswith(".")]
    target = out / "SHA256SUMS"
    target.write_text("\n".join(lines) + "\n")
    return target


def read_sums(out: Path) -> dict[str, str]:
    sums: dict[str, str] = {}
    for line in (out / "SHA256SUMS").read_text().splitlines():
        digest, _, name = line.partition("  ")
        if digest and name:
            sums[name] = digest
    return sums


def archive_names(path: Path) -> list[str]:
    if path.suffix == ".zip":
        with zipfile.ZipFile(path) as zf:
            return zf.namelist()
    with tarfile.open(path) as tar:
        return tar.getnames()


def verify(out: Path, strict: bool = False) -> list[str]:
    """Return what is wrong with a release directory; an empty list means it is sound."""
    problems: list[str] = []
    if not (out / "SHA256SUMS").is_file():
        return [f"{out}/SHA256SUMS is missing"]
    sums = read_sums(out)
    files = {p.name for p in out.iterdir() if p.is_file() and p.name != "SHA256SUMS" and not p.name.startswith(".")}
    for stray in sorted(p.name for p in out.iterdir() if p.name.startswith(".")):
        problems.append(f"{stray} does not belong in a release directory")
    for name in sorted(files - set(sums)):
        problems.append(f"{name} is not listed in SHA256SUMS")
    for name, digest in sorted(sums.items()):
        if name not in files:
            problems.append(f"SHA256SUMS lists {name}, which is not there")
        elif sha256(out / name) != digest:
            problems.append(f"{name}: checksum does not match")
    for path in sorted(out.iterdir()):
        n = path.name
        m = re.match(r"docket-(tui|desktop)_([^_]+)_(\w+)_(\w+)\.(tar\.gz|zip)$", n)
        if m:
            program, version, goos, _arch, _ext = m.groups()
            if version != VERSION:
                problems.append(f"{n}: version {version} is not {VERSION}")
            exe = f"docket-{program}" + (".exe" if goos == "windows" else "")
            names = archive_names(path)
            top = n.removesuffix(".tar.gz").removesuffix(".zip")
            for needed in (exe, "LICENSE", "README.txt"):
                if f"{top}/{needed}" not in names:
                    problems.append(f"{n}: {needed} is missing from the archive")
            if program == "desktop" and goos == "linux":
                for needed in ("in.langersword.Docket.desktop", "in.langersword.Docket.png"):
                    if f"{top}/{needed}" not in names:
                        problems.append(f"{n}: {needed} is missing from the archive")
        portable = re.match(r"docket-portable_([^_]+)_windows_(\w+)\.zip$", n)
        if portable:
            names = archive_names(path)
            top = n.removesuffix(".zip")
            for needed in ("docket-tui.exe", "docket-desktop.exe", "docket-portable", "README.txt", "LICENSE"):
                if f"{top}/{needed}" not in names:
                    problems.append(f"{n}: {needed} is missing from the archive (the marker is what makes it portable)")
        if n.endswith(".pyz"):
            with zipfile.ZipFile(path) as zf:
                if "__main__.py" not in zf.namelist():
                    problems.append(f"{n}: no __main__.py, it cannot run")
            result = subprocess.run([sys.executable, str(path), "--version"], capture_output=True, text=True)
            if result.returncode != 0 or VERSION not in result.stdout:
                problems.append(f"{n}: --version printed {result.stdout!r} {result.stderr!r}")
        if n.endswith(".deb"):
            members = path.read_bytes()
            if not members.startswith(b"!<arch>\n") or b"debian-binary" not in members[:80]:
                problems.append(f"{n}: not an ar archive with debian-binary first")
    expected = {f"docket-tui_{VERSION}_{o}_{a}.{'zip' if o == 'windows' else 'tar.gz'}" for o, a in TUI_TARGETS}
    if strict:  # what a published release must carry: every platform, every package
        expected |= {f"docket-desktop_{VERSION}_{o}_{a}.{'zip' if o == 'windows' else 'tar.gz'}"
                     for o, a in DESKTOP_TARGETS}
        expected |= {f"docket_{VERSION}.pyz", f"docket-{VERSION}.tar.gz", f"docket-{VERSION}-py3-none-any.whl",
                     f"docket-portable_{VERSION}_windows_amd64.zip"}
        expected |= {f"{p}_{VERSION}_{a}.deb" for p in ("docket", "docket-desktop") for a in ("amd64", "arm64")}
    for name in sorted(expected - files):
        problems.append(f"{name} is missing")
    return problems


# ---- build -------------------------------------------------------------------------------------------------

def cmd_build(args: argparse.Namespace) -> int:
    out = Path(args.out).resolve()
    if out.exists():
        shutil.rmtree(out)
    out.mkdir(parents=True)
    stage = Path(tempfile.mkdtemp(prefix="docket-stage-"))
    try:
        system, arch = host()
        print(f"building docket {VERSION} on {system}/{arch} into {out}")
        host_tui: Path | None = None
        if not args.skip_tui:
            for goos, goarch in TUI_TARGETS:
                build_tui(goos, goarch, out, stage)
                if (goos, goarch) == (system, arch):
                    host_tui = stage / f"tui-{goos}-{goarch}" / "docket-tui"
        pyz = build_pyz(out, stage) if not args.skip_pyz else None
        if not args.skip_python:
            build_python(out)
        desktop_binary: Path | None = None
        if not args.skip_desktop and build_desktop(out, stage):
            desktop_binary = ROOT / "desktop-native" / "target" / "release" / "docket-desktop"
        if not args.skip_deb and system == "linux" and pyz:
            build_debs(out, arch, host_tui, desktop_binary, pyz)
        write_sums(out)
    finally:
        shutil.rmtree(stage, ignore_errors=True)
    problems = verify(out) if not (args.skip_tui or args.skip_python) else []
    for problem in problems:
        print("PROBLEM:", problem, file=sys.stderr)
    print(f"\n{len(list(out.iterdir()))} files in {out}")
    for p in sorted(out.iterdir()):
        print(f"  {p.stat().st_size:>10,}  {p.name}")
    return 1 if problems else 0


def cmd_verify(args: argparse.Namespace) -> int:
    problems = verify(Path(args.dir).resolve(), strict=args.strict)
    for problem in problems:
        print("PROBLEM:", problem, file=sys.stderr)
    print("release directory is sound" if not problems else f"{len(problems)} problem(s)")
    return 1 if problems else 0


# ---- package manager manifests -----------------------------------------------------------------------------

def cmd_render(args: argparse.Namespace) -> int:
    """Fill the templates in packaging/ from a real SHA256SUMS, so a manifest can never name a digest
    that was not computed from a file in the release."""
    dist = Path(args.dist).resolve()
    sums = read_sums(dist)
    tag = f"v{VERSION}"
    base = args.base_url or f"https://github.com/{REPO}/releases/download/{tag}"

    def digest(name: str) -> str:
        if name not in sums:
            raise SystemExit(f"render: {name} is not in {dist}/SHA256SUMS")
        return sums[name]

    values = {"VERSION": VERSION, "TAG": tag, "BASE": base, "HOMEPAGE": HOMEPAGE, "REPO": REPO}
    for goos, goarch in TUI_TARGETS:
        ext = "zip" if goos == "windows" else "tar.gz"
        values[f"TUI_{goos}_{goarch}_URL"] = f"{base}/docket-tui_{VERSION}_{goos}_{goarch}.{ext}"
        values[f"TUI_{goos}_{goarch}_SHA"] = digest(f"docket-tui_{VERSION}_{goos}_{goarch}.{ext}")
    values["PYZ_URL"] = f"{base}/docket_{VERSION}.pyz"
    values["PYZ_SHA"] = digest(f"docket_{VERSION}.pyz")
    for goos, goarch in TUI_TARGETS:
        ext = "zip" if goos == "windows" else "tar.gz"
        name = f"docket-desktop_{VERSION}_{goos}_{goarch}.{ext}"
        if name in sums:  # a machine builds the desktop app for itself only; the CI publish job has them all
            values[f"DESKTOP_{goos}_{goarch}_URL"] = f"{base}/{name}"
            values[f"DESKTOP_{goos}_{goarch}_SHA"] = sums[name]

    out = Path(args.out).resolve()
    count = 0
    for template in sorted((ROOT / "packaging").rglob("*.tmpl")):
        text = template.read_text()
        for key, value in values.items():
            text = text.replace("{{" + key + "}}", value)
        left = sorted(set(re.findall(r"\{\{([A-Z_a-z0-9]+)\}\}", text)))
        if left and not args.strict and all(name.startswith("DESKTOP_") for name in left):
            # A machine builds the desktop app only for itself; CI renders with --strict, with all of them.
            print(f"skipped {template.name}: no desktop archive for {', '.join(left)} in this release directory")
            continue
        if left:
            raise SystemExit(f"render: {template.name} needs {left}, which are not in {dist}/SHA256SUMS")
        target = out / template.relative_to(ROOT / "packaging").with_suffix("")
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)
        if target.suffix == ".json":
            json.loads(text)  # a manifest that is not JSON is worse than none
        print("rendered", target.relative_to(out))
        count += 1
    return 0 if count else 1


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    build = sub.add_parser("build", help="build every artifact this machine can make")
    build.add_argument("--out", default=str(DIST))
    for flag in ("tui", "desktop", "python", "pyz", "deb"):
        build.add_argument(f"--skip-{flag}", action="store_true")
    build.set_defaults(func=cmd_build)
    check = sub.add_parser("verify", help="check SHA256SUMS and the contents of every artifact")
    check.add_argument("dir", nargs="?", default=str(DIST))
    check.add_argument("--strict", action="store_true", help="also require every platform and package of a published release")
    check.set_defaults(func=cmd_verify)
    debs = sub.add_parser("debs", help="build the .deb files from the archives in a release directory")
    debs.add_argument("--dist", default=str(DIST))
    debs.set_defaults(func=cmd_debs)
    portable = sub.add_parser("portable", help="build the portable Windows zip from the published archives")
    portable.add_argument("--dist", default=str(DIST))
    portable.set_defaults(func=cmd_portable)
    pyz = sub.add_parser("pyz", help="build only the single-file CLI")
    pyz.add_argument("--out", default=str(ROOT / "build"))
    pyz.set_defaults(func=cmd_pyz)
    sums = sub.add_parser("sums", help="write SHA256SUMS for a release directory")
    sums.add_argument("dir", nargs="?", default=str(DIST))
    sums.set_defaults(func=cmd_sums)
    render = sub.add_parser("render", help="fill the package-manager templates from SHA256SUMS")
    render.add_argument("--dist", default=str(DIST))
    render.add_argument("--out", default=str(ROOT / "dist" / "packaging"))
    render.add_argument("--base-url", default="")
    render.add_argument("--strict", action="store_true", help="fail when any archive a manifest names is missing")
    render.set_defaults(func=cmd_render)
    args = parser.parse_args(argv)
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
