"""scripts/release.py: the properties a release depends on, each from a bug found while building one."""
from __future__ import annotations

import importlib.util
import io
import json
import re
import subprocess
import sys
import tarfile
import zipfile
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("release_tool", ROOT / "scripts" / "release.py")
release = importlib.util.module_from_spec(spec)
sys.modules["release_tool"] = release
spec.loader.exec_module(release)


def test_every_version_in_the_repo_agrees():
    """One VERSION file; the Python package, the Rust crate and its lockfile must match it."""
    version = (ROOT / "VERSION").read_text().strip()
    assert re.fullmatch(r"\d+\.\d+\.\d+", version)
    import docket

    assert docket.__version__ == version
    cargo = (ROOT / "desktop-native" / "Cargo.toml").read_text()
    assert re.search(rf'^version = "{re.escape(version)}"$', cargo, re.M), "desktop-native/Cargo.toml"
    lock = (ROOT / "desktop-native" / "Cargo.lock").read_text()
    assert re.search(rf'name = "docket-desktop"\nversion = "{re.escape(version)}"', lock), "Cargo.lock"
    pyproject = (ROOT / "pyproject.toml").read_text()
    assert 'dynamic = ["version"]' in pyproject and "docket.__version__" in pyproject


def test_min_glibc_reads_the_newest_symbol_version(tmp_path):
    binary = tmp_path / "prog"
    binary.write_bytes(b"\x7fELF\0GLIBC_2.17\0GLIBC_2.34\0GLIBC_2.9\0GLIBC_2.43\0junk")
    assert release.min_glibc(binary) == "2.43", "2.9 must not beat 2.43: compare numbers, not strings"
    binary.write_bytes(b"\x7fELF no libc symbols at all")
    assert release.min_glibc(binary) is None


def _members(deb: bytes) -> dict[str, bytes]:
    assert deb.startswith(b"!<arch>\n")
    pos, out = 8, {}
    while pos < len(deb):
        header = deb[pos:pos + 60]
        assert header[58:60] == b"`\n", "bad ar member header"
        name, size = header[:16].decode().strip(), int(header[48:58])
        out[name] = deb[pos + 60:pos + 60 + size]
        pos += 60 + size + (size % 2)
    return out


def test_deb_is_a_wellformed_ar_with_one_control_paragraph(tmp_path):
    control = {"Package": "demo", "Version": "1.0", "Architecture": "amd64", "Maintainer": "x <x@example.com>",
               # The bug: a description ending in a newline put a blank line in the control file,
               # which dpkg reads as a second package.
               "Description": "Demo\n A long line.\n"}
    deb = release.write_deb(tmp_path / "demo.deb", control, {"usr/bin/demo": (b"#!/bin/sh\n", 0o755)})
    members = _members(deb.read_bytes())
    assert list(members) == ["debian-binary", "control.tar.gz", "data.tar.gz"], "debian-binary must be first"
    assert members["debian-binary"] == b"2.0\n"
    with tarfile.open(fileobj=io.BytesIO(members["control.tar.gz"])) as tar:
        text = tar.extractfile("./control").read().decode()
    assert not re.search(r"\n\s*\n", text), "blank line in control"
    assert text.strip().splitlines()[-2:] == ["Description: Demo", " A long line."], "Description goes last"
    with tarfile.open(fileobj=io.BytesIO(members["data.tar.gz"])) as tar:
        names = tar.getnames()
        info = tar.getmember("./usr/bin/demo")
    assert {"./usr", "./usr/bin"} <= set(names), "parent directories must be listed"
    assert info.uid == info.gid == 0 and info.mode == 0o755 and info.mtime == 0


def test_archives_are_byte_for_byte_reproducible(tmp_path):
    binary = tmp_path / "docket-tui"
    binary.write_bytes(b"\x7fELF payload")
    binary.chmod(0o755)
    (tmp_path / "LICENSE").write_text("MIT")
    files = {"docket-tui": binary, "LICENSE": tmp_path / "LICENSE"}
    (tmp_path / "a").mkdir()
    (tmp_path / "b").mkdir()
    a = release.make_archive("x_1_linux_amd64", files, False, tmp_path / "a")
    b = release.make_archive("x_1_linux_amd64", files, False, tmp_path / "b")
    assert release.sha256(a) == release.sha256(b)
    with tarfile.open(a) as tar:
        assert {n.split("/")[0] for n in tar.getnames()} == {"x_1_linux_amd64"}
        assert tar.getmember("x_1_linux_amd64/docket-tui").mode == 0o755
        assert tar.getmember("x_1_linux_amd64/LICENSE").mode == 0o644


DESKTOP_PLATFORMS = {("linux", "amd64"), ("linux", "arm64"), ("darwin", "arm64"), ("darwin", "amd64"), ("windows", "amd64")}


def _fake_release(root: Path) -> Path:
    """A complete release directory whose archives hold the right file names."""
    v = release.VERSION
    out = root / "rel"
    out.mkdir()
    for goos, goarch in release.TUI_TARGETS:
        for program in ("tui", "desktop"):
            if program == "desktop" and (goos, goarch) not in DESKTOP_PLATFORMS:
                continue
            exe = f"docket-{program}" + (".exe" if goos == "windows" else "")
            name = f"docket-{program}_{v}_{goos}_{goarch}"
            members = {exe: b"bin", "LICENSE": b"MIT", "README.txt": b"hi"}
            if program == "desktop" and goos == "linux":
                members.update({"in.langersword.Docket.desktop": b"d", "in.langersword.Docket.png": b"p"})
            if goos == "windows":
                with zipfile.ZipFile(out / f"{name}.zip", "w") as zf:
                    for inside, data in members.items():
                        zf.writestr(f"{name}/{inside}", data)
            else:
                with tarfile.open(out / f"{name}.tar.gz", "w:gz") as tar:
                    for inside, data in members.items():
                        info = tarfile.TarInfo(f"{name}/{inside}")
                        info.size = len(data)
                        tar.addfile(info, io.BytesIO(data))
    release.build_pyz(out, root)  # a real, runnable pyz: verify probes it with --version
    release.main(["portable", "--dist", str(out)])
    release.write_sums(out)
    return out


def test_a_complete_release_verifies_and_every_tamper_is_caught(tmp_path):
    out = _fake_release(tmp_path)
    assert release.verify(out) == []

    victim = out / f"docket-tui_{release.VERSION}_linux_amd64.tar.gz"
    original = victim.read_bytes()
    victim.write_bytes(original + b"x")
    assert any("checksum does not match" in p for p in release.verify(out))
    victim.write_bytes(original)

    (out / "stray.bin").write_bytes(b"?")
    assert any("not listed in SHA256SUMS" in p for p in release.verify(out))
    (out / "stray.bin").unlink()

    (out / ".gitignore").write_text("*")  # uv build leaves one; it must never ship
    assert any("does not belong" in p for p in release.verify(out))
    (out / ".gitignore").unlink()

    victim.unlink()
    problems = release.verify(out)
    assert any("lists docket-tui" in p for p in problems) and any("is missing" in p for p in problems)


def test_manifests_are_rendered_only_from_real_digests(tmp_path):
    out = _fake_release(tmp_path)
    sums = release.read_sums(out)
    dest = tmp_path / "rendered"
    assert release.main(["render", "--dist", str(out), "--out", str(dest), "--strict"]) == 0
    formula = (dest / "homebrew" / "Formula" / "docket.rb").read_text()
    assert sums[f"docket-tui_{release.VERSION}_darwin_arm64.tar.gz"] in formula
    assert sums[f"docket_{release.VERSION}.pyz"] in formula
    scoop = json.loads((dest / "scoop" / "docket-tui.json").read_text())
    assert scoop["architecture"]["64bit"]["hash"] == sums[f"docket-tui_{release.VERSION}_windows_amd64.zip"]
    assert scoop["version"] == release.VERSION
    cask = (dest / "homebrew" / "Casks" / "docket-desktop.rb").read_text()
    assert sums[f"docket-desktop_{release.VERSION}_darwin_arm64.tar.gz"] in cask
    for path in dest.rglob("*"):
        if path.is_file():
            assert not re.search(r"\{\{[A-Za-z_]+\}\}", path.read_text()), path


def test_render_refuses_a_missing_archive_in_strict_mode_and_skips_otherwise(tmp_path):
    out = _fake_release(tmp_path)
    (out / f"docket-desktop_{release.VERSION}_darwin_arm64.tar.gz").unlink()
    release.write_sums(out)
    with pytest.raises(SystemExit) as exc:
        release.main(["render", "--dist", str(out), "--out", str(tmp_path / "strict"), "--strict"])
    assert "DESKTOP_darwin_arm64" in str(exc.value)
    assert release.main(["render", "--dist", str(out), "--out", str(tmp_path / "lenient")]) == 0
    assert not (tmp_path / "lenient" / "homebrew" / "Casks" / "docket-desktop.rb").exists()
    assert (tmp_path / "lenient" / "homebrew" / "Formula" / "docket.rb").exists()


def test_the_pyz_runs_reports_the_version_and_carries_the_icon(tmp_path):
    release.build_pyz(tmp_path, tmp_path)
    pyz = tmp_path / f"docket_{release.VERSION}.pyz"
    result = subprocess.run([sys.executable, str(pyz), "--version"], capture_output=True, text=True)
    assert result.stdout.strip() == f"docket {release.VERSION}", result.stderr
    with zipfile.ZipFile(pyz) as zf:
        assert "docket/data/in.langersword.Docket.png" in zf.namelist(), "`docket install` needs the icon"


def test_debs_are_built_from_the_archives_and_hold_their_exact_bytes(tmp_path):
    out = _fake_release(tmp_path)
    assert release.main(["debs", "--dist", str(out)]) == 0
    for arch in ("amd64", "arm64"):
        for package, binary in (("docket", "usr/bin/docket-tui"), ("docket-desktop", "usr/bin/docket-desktop")):
            deb = out / f"{package}_{release.VERSION}_{arch}.deb"
            assert deb.is_file(), deb.name
            with tarfile.open(fileobj=io.BytesIO(_members(deb.read_bytes())["data.tar.gz"])) as tar:
                assert tar.extractfile(f"./{binary}").read() == b"bin", "a package must hold the archive's bytes"
            with tarfile.open(fileobj=io.BytesIO(_members(deb.read_bytes())["control.tar.gz"])) as tar:
                assert f"Architecture: {arch}" in tar.extractfile("./control").read().decode()


def test_strict_verify_demands_every_platform_and_package(tmp_path):
    out = _fake_release(tmp_path)
    assert release.verify(out) == [], "a partial release is fine unless it is being published"
    missing = release.verify(out, strict=True)
    for needed in (f"docket-{release.VERSION}-py3-none-any.whl", f"docket-{release.VERSION}.tar.gz",
                   f"docket_{release.VERSION}_arm64.deb", f"docket-desktop_{release.VERSION}_amd64.deb"):
        assert any(needed in p for p in missing), needed
    release.main(["debs", "--dist", str(out)])
    (out / f"docket-{release.VERSION}-py3-none-any.whl").write_bytes(b"w")
    (out / f"docket-{release.VERSION}.tar.gz").write_bytes(b"s")
    release.write_sums(out)
    assert release.verify(out, strict=True) == []
    (out / f"docket-desktop_{release.VERSION}_windows_amd64.zip").unlink()
    release.write_sums(out)
    assert any("docket-desktop" in p and "windows_amd64" in p for p in release.verify(out, strict=True))


def test_the_pyz_is_reproducible_across_machines(tmp_path):
    """Two CI runners must build identical bytes from the same source: no mtimes in the zip."""
    import os
    import shutil
    import time

    first, second = tmp_path / "a", tmp_path / "b"
    first.mkdir()
    second.mkdir()
    release.build_pyz(first, first)
    time.sleep(2.2)  # a different wall clock, as on another runner (zip time has 2-second resolution)
    for path in (ROOT / "docket").rglob("*.py"):
        os.utime(path, None)
    release.build_pyz(second, second)
    name = f"docket_{release.VERSION}.pyz"
    assert release.sha256(first / name) == release.sha256(second / name)
    shutil.rmtree(first)


def test_the_portable_zip_holds_both_programs_and_the_marker_that_makes_it_portable(tmp_path):
    out = _fake_release(tmp_path)
    zip_path = out / f"docket-portable_{release.VERSION}_windows_amd64.zip"
    top = zip_path.stem
    with zipfile.ZipFile(zip_path) as zf:
        names = set(zf.namelist())
        assert {f"{top}/{n}" for n in ("docket-tui.exe", "docket-desktop.exe", "docket-portable", "README.txt", "LICENSE")} <= names
        assert zf.read(f"{top}/docket-tui.exe") == b"bin", "the exe must be the published one, byte for byte"
        readme = zf.read(f"{top}/README.txt").decode()
    assert "docket-data" in readme and "administrator" in readme
    # losing the marker is the one way this archive stops being portable, so verify must notice
    stripped = tmp_path / "stripped.zip"
    with zipfile.ZipFile(zip_path) as src, zipfile.ZipFile(stripped, "w") as dst:
        for item in src.infolist():
            if not item.filename.endswith("/docket-portable"):
                dst.writestr(item, src.read(item.filename))
    stripped.replace(zip_path)
    release.write_sums(out)
    assert any("docket-portable is missing" in p for p in release.verify(out))
