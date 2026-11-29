"""install.sh against a release directory served over local HTTP.

The release is synthetic (tiny scripts that print a version) so the test runs anywhere in a second;
`scripts/release.py build` plus a manual run of the installer covers the real artifacts.
"""
from __future__ import annotations

import hashlib
import http.server
import io
import os
import platform
import shutil
import subprocess
import tarfile
import threading
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
INSTALL = ROOT / "install.sh"
VERSION = (ROOT / "VERSION").read_text().strip()

pytestmark = pytest.mark.skipif(os.name == "nt", reason="install.sh is POSIX; install.ps1 covers Windows")

OS = {"Linux": "linux", "Darwin": "darwin"}.get(platform.system(), "linux")
ARCH = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(platform.machine().lower(), "amd64")


def _script(name: str) -> bytes:
    return f'#!/bin/sh\necho "{name} {VERSION}"\n'.encode()


def _tar(name: str, files: dict[str, bytes]) -> bytes:
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w:gz") as tar:
        for inside, data in files.items():
            info = tarfile.TarInfo(f"{name}/{inside}")
            info.size = len(data)
            info.mode = 0o755 if not inside.endswith((".desktop", ".png")) else 0o644
            tar.addfile(info, io.BytesIO(data))
    return raw.getvalue()


@pytest.fixture
def release(tmp_path: Path) -> Path:
    out = tmp_path / "release"
    out.mkdir()
    (out / f"docket_{VERSION}.pyz").write_bytes(_script("docket"))
    tui = f"docket-tui_{VERSION}_{OS}_{ARCH}"
    (out / f"{tui}.tar.gz").write_bytes(_tar(tui, {"docket-tui": _script("docket-tui"), "LICENSE": b"MIT\n"}))
    desktop = f"docket-desktop_{VERSION}_{OS}_{ARCH}"
    (out / f"{desktop}.tar.gz").write_bytes(_tar(desktop, {
        "docket-desktop": _script("docket-desktop"),
        "in.langersword.Docket.desktop": b"[Desktop Entry]\nType=Application\nName=Docket\nExec=docket-desktop\nIcon=in.langersword.Docket\n",
        "in.langersword.Docket.png": b"\x89PNG fake",
    }))
    sums = "".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in sorted(out.iterdir()))
    (out / "SHA256SUMS").write_text(sums)
    return out


@pytest.fixture
def server(release: Path):
    handler = lambda *a, **k: http.server.SimpleHTTPRequestHandler(*a, directory=str(release), **k)  # noqa: E731
    httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
    handler.log_message = lambda *a, **k: None  # type: ignore[attr-defined]
    http.server.SimpleHTTPRequestHandler.log_message = lambda *a, **k: None  # quiet
    thread = threading.Thread(target=httpd.serve_forever, daemon=True)
    thread.start()
    yield f"http://127.0.0.1:{httpd.server_address[1]}"
    httpd.shutdown()


def run(args: list[str], prefix: Path, **extra) -> subprocess.CompletedProcess:
    env = dict(os.environ, HOME=str(prefix / "home"), PATH=os.environ["PATH"])
    env.pop("DOCKET_BASE_URL", None)
    env.update(extra)
    (prefix / "home").mkdir(exist_ok=True)
    return subprocess.run(["sh", str(INSTALL), *args], capture_output=True, text=True, env=env, timeout=60)


def test_installs_cli_and_tui_by_default_and_they_run(server, tmp_path):
    prefix = tmp_path / "p"
    result = run(["--version", VERSION, "--base-url", server, "--prefix", str(prefix)], tmp_path)
    assert result.returncode == 0, result.stderr
    for name in ("docket", "docket-tui"):
        binary = prefix / "bin" / name
        assert binary.is_file() and os.access(binary, os.X_OK), name
        assert subprocess.run([str(binary), "--version"], capture_output=True, text=True).stdout.strip() == f"{name} {VERSION}"
    assert not (prefix / "bin" / "docket-desktop").exists(), "desktop is opt-in"


def test_desktop_installs_a_menu_entry_that_points_at_the_installed_binary(server, tmp_path):
    prefix = tmp_path / "p"
    result = run(["--components", "desktop", "--version", VERSION, "--base-url", server, "--prefix", str(prefix)], tmp_path)
    assert result.returncode == 0, result.stderr
    assert (prefix / "bin" / "docket-desktop").is_file()
    if OS == "linux":
        entry = (prefix / "share" / "applications" / "in.langersword.Docket.desktop").read_text()
        assert f"Exec={prefix}/bin/docket-desktop" in entry
        assert (prefix / "share" / "icons" / "hicolor" / "512x512" / "apps" / "in.langersword.Docket.png").is_file()


def test_a_tampered_download_is_refused_and_nothing_is_installed(release, server, tmp_path):
    victim = release / f"docket-tui_{VERSION}_{OS}_{ARCH}.tar.gz"
    victim.write_bytes(victim.read_bytes() + b"tampered")
    prefix = tmp_path / "p"
    result = run(["--components", "cli,tui", "--version", VERSION, "--base-url", server, "--prefix", str(prefix)], tmp_path)
    assert result.returncode != 0
    assert "checksum mismatch" in result.stderr
    assert not (prefix / "bin" / "docket-tui").exists()


def test_a_file_missing_from_the_checksums_is_refused(release, server, tmp_path):
    sums = release / "SHA256SUMS"
    sums.write_text("".join(line for line in sums.read_text().splitlines(keepends=True) if ".pyz" not in line))
    result = run(["--components", "cli", "--version", VERSION, "--base-url", server, "--prefix", str(tmp_path / "p")], tmp_path)
    assert result.returncode != 0
    assert "not listed in SHA256SUMS" in result.stderr


def test_plain_http_to_another_host_is_refused(tmp_path):
    result = run(["--version", VERSION, "--base-url", "http://example.com/releases", "--prefix", str(tmp_path / "p")], tmp_path)
    assert result.returncode != 0
    assert "https" in result.stderr


def test_dry_run_downloads_and_writes_nothing(tmp_path):
    prefix = tmp_path / "p"
    result = run(["--dry-run", "--components", "cli,tui,desktop", "--version", VERSION, "--prefix", str(prefix)], tmp_path)
    assert result.returncode == 0, result.stderr
    assert f"docket_{VERSION}.pyz" in result.stdout and f"docket-desktop_{VERSION}_{OS}_{ARCH}.tar.gz" in result.stdout
    assert not prefix.exists()


def test_uninstall_removes_what_it_installed_and_only_that(server, tmp_path):
    prefix = tmp_path / "p"
    run(["--components", "cli,tui,desktop", "--version", VERSION, "--base-url", server, "--prefix", str(prefix)], tmp_path)
    keep = prefix / "bin" / "something-else"
    keep.write_text("mine")
    result = run(["--uninstall", "--prefix", str(prefix)], tmp_path)
    assert result.returncode == 0, result.stderr
    for name in ("docket", "docket-tui", "docket-desktop"):
        assert not (prefix / "bin" / name).exists()
    assert keep.read_text() == "mine"


@pytest.mark.parametrize("bad", ["--components", "--components rubbish", "--components cli,evil", "--version", "--nope"])
def test_bad_arguments_fail_with_a_message(bad, tmp_path):
    result = run(bad.split(), tmp_path)
    assert result.returncode != 0
    assert result.stderr.strip()


def test_odd_versions_are_refused(tmp_path):
    result = run(["--version", "1.0;rm -rf /", "--dry-run"], tmp_path)
    assert result.returncode != 0
    assert "odd version" in result.stderr


def test_the_script_is_posix_shell_clean():
    if shutil.which("shellcheck") is None:
        pytest.skip("shellcheck not installed")
    result = subprocess.run(["shellcheck", "-s", "sh", str(INSTALL)], capture_output=True, text=True)
    assert result.returncode == 0, result.stdout
