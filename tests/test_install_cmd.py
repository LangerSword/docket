"""`docket install` and `docket doctor`."""
from __future__ import annotations

import os
import platform
import stat
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent


def docket(*args: str, home: Path, extra_path: Path | None = None, **env) -> subprocess.CompletedProcess:
    path = os.pathsep.join(filter(None, [str(extra_path) if extra_path else "", "/usr/bin", "/bin"]))
    environment = {"HOME": str(home), "PATH": path, "PYTHONPATH": str(ROOT), "XDG_CONFIG_HOME": str(home / "cfg"),
                   "XDG_DATA_HOME": str(home / "share"), **env}
    return subprocess.run([sys.executable, "-m", "docket.cli", *args], capture_output=True, text=True,
                          env=environment, cwd=home, timeout=60)


def fake_binary(directory: Path, name: str, body: str) -> Path:
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / name
    path.write_text(f"#!/bin/sh\n{body}\n")
    path.chmod(path.stat().st_mode | stat.S_IXUSR)
    return path


linux_only = pytest.mark.skipif(platform.system() != "Linux", reason="the menu entry is a Linux feature")


@linux_only
def test_install_writes_a_menu_entry_pointing_at_the_real_binary_and_uninstall_removes_it(tmp_path):
    bin_dir = tmp_path / "bin"
    binary = fake_binary(bin_dir, "docket-desktop", 'echo "docket-desktop 0.0.0"')
    prefix = tmp_path / "prefix"
    result = docket("install", "--prefix", str(prefix), home=tmp_path, extra_path=bin_dir)
    assert result.returncode == 0, result.stderr
    entry = prefix / "share" / "applications" / "in.langersword.Docket.desktop"
    icon = prefix / "share" / "icons" / "hicolor" / "512x512" / "apps" / "in.langersword.Docket.png"
    text = entry.read_text()
    assert f"Exec={binary.resolve()}" in text
    assert "StartupWMClass=in.langersword.Docket" in text and "Icon=in.langersword.Docket" in text
    assert icon.read_bytes().startswith(b"\x89PNG"), "the icon must be a real PNG shipped in the package"
    gone = docket("install", "--uninstall", "--prefix", str(prefix), home=tmp_path)
    assert gone.returncode == 0 and not entry.exists() and not icon.exists()


@linux_only
def test_install_without_the_desktop_app_says_what_to_do_instead_of_writing_a_dead_entry(tmp_path, monkeypatch, capsys):
    # In-process: the launcher also searches this checkout's build directory, which would find the
    # developer's own binary and make the test depend on whether they had built one.
    import argparse

    from docket import install

    monkeypatch.setattr(install, "find_binary", lambda name: None)
    prefix = tmp_path / "prefix"
    assert install.cmd_install(argparse.Namespace(prefix=str(prefix), uninstall=False), None) == 2
    assert "not installed" in capsys.readouterr().err
    assert not (prefix / "share").exists()


@linux_only
def test_a_path_with_a_space_is_quoted_in_the_entry(tmp_path):
    bin_dir = tmp_path / "my bin"
    binary = fake_binary(bin_dir, "docket-desktop", "true")
    prefix = tmp_path / "prefix"
    assert docket("install", "--prefix", str(prefix), home=tmp_path, extra_path=bin_dir).returncode == 0
    assert f'Exec="{binary.resolve()}"' in (prefix / "share" / "applications" / "in.langersword.Docket.desktop").read_text()


def test_doctor_reports_each_program_and_flags_an_older_build(tmp_path):
    bin_dir = tmp_path / "bin"
    fake_binary(bin_dir, "docket-tui", 'echo "docket-tui 9.9.9"')
    # the old Tauri app: ignores --version and tries to open a window
    fake_binary(bin_dir, "docket-desktop", 'echo "panic: no display" >&2; exit 101')
    result = docket("doctor", home=tmp_path, extra_path=bin_dir)
    assert result.returncode == 0, result.stderr
    assert "docket-tui 9.9.9" in result.stdout
    assert "an older build that does not answer --version" in result.stdout.split("desktop", 1)[1]


def test_doctor_names_environment_variables_but_never_shows_a_secret(tmp_path):
    secret = "tok-SECRET-1234567890"
    result = docket("doctor", home=tmp_path, DOCKET_TOKEN=secret, DOCKET_SIGNING_KEY="key-SECRET-0987")
    assert "DOCKET_TOKEN=set" in result.stdout and "DOCKET_SIGNING_KEY=set" in result.stdout
    assert secret not in result.stdout + result.stderr and "SECRET" not in result.stdout + result.stderr
