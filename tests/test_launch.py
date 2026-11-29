"""`docket` opens the TUI and the desktop app; every other command is untouched."""
from __future__ import annotations

import os
import stat
import subprocess
import sys
from pathlib import Path

import pytest

from docket import cli, launch


pytestmark = pytest.mark.skipif(os.name == "nt", reason="the fake binaries are POSIX shell scripts")


def fake_binary(directory: Path, name: str, log: Path) -> Path:
    """A real executable that records its argv, so the hand-off is observed, not assumed."""
    path = directory / name
    path.write_text(f"#!/bin/sh\nprintf '%s\\n' \"$@\" > '{log}'\nexit 7\n")
    path.chmod(path.stat().st_mode | stat.S_IXUSR)
    return path


@pytest.fixture
def isolated(tmp_path, monkeypatch):
    """No real binary can be found: an empty PATH and empty extra search directories."""
    monkeypatch.setenv("PATH", str(tmp_path / "bin"))
    (tmp_path / "bin").mkdir()
    monkeypatch.setattr(launch, "EXTRA_DIRS", {launch.TUI_NAME: (), launch.APP_NAME: ()})
    monkeypatch.setattr(launch, "_exec", lambda path, args: subprocess.call([path, *args]))
    return tmp_path


def test_bare_docket_opens_the_tui(isolated):
    log = isolated / "argv.txt"
    fake_binary(isolated / "bin", "docket-tui", log)
    assert cli.main([]) == 7, "the TUI's own exit code must come back"
    assert log.read_text().split() == [], "a bare `docket` passes no arguments"


def test_docket_tui_passes_its_flags_through(isolated):
    log = isolated / "argv.txt"
    fake_binary(isolated / "bin", "docket-tui", log)
    assert cli.main(["tui", "--api", "http://127.0.0.1:8765", "--screen", "help"]) == 7
    assert log.read_text().split() == ["--api", "http://127.0.0.1:8765", "--screen", "help"]


def test_docket_app_opens_the_desktop_app(isolated):
    log = isolated / "argv.txt"
    fake_binary(isolated / "bin", "docket-desktop", log)
    assert cli.main(["app"]) == 7
    assert log.exists()


def test_a_missing_tui_says_how_to_get_it(isolated, capsys):
    assert cli.main([]) == 2
    err = capsys.readouterr().err
    assert "make tui-install" in err


def test_a_missing_desktop_app_says_how_to_get_it(isolated, capsys):
    assert cli.main(["app"]) == 2
    assert "cargo build --release" in capsys.readouterr().err


def test_the_repository_build_directory_is_searched_after_path(tmp_path, monkeypatch):
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    (tmp_path / "empty").mkdir()
    build = tmp_path / "build"
    build.mkdir()
    log = tmp_path / "argv.txt"
    binary = fake_binary(build, "docket-tui", log)
    monkeypatch.setattr(launch, "EXTRA_DIRS", {launch.TUI_NAME: (build,), launch.APP_NAME: ()})
    assert launch.find_binary("docket-tui") == str(binary)
    assert launch.find_binary("docket-desktop") is None


def test_a_file_that_is_not_executable_is_not_launched(tmp_path, monkeypatch):
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    (tmp_path / "empty").mkdir()
    plain = tmp_path / "docket-tui"
    plain.write_text("not a program")
    plain.chmod(0o644)
    monkeypatch.setattr(launch, "EXTRA_DIRS", {launch.TUI_NAME: (tmp_path,), launch.APP_NAME: ()})
    assert launch.find_binary("docket-tui") is None


def test_the_hand_off_replaces_the_process_on_posix(monkeypatch, tmp_path):
    """On POSIX the child owns the terminal (Ctrl+C, resize), so it is exec'd, not wrapped."""
    if os.name == "nt":
        pytest.skip("Windows has no exec")
    seen = {}
    monkeypatch.setattr(launch.os, "execv", lambda path, argv: seen.update(path=path, argv=argv))
    launch._exec("/usr/bin/docket-tui", ["--x"])
    assert seen == {"path": "/usr/bin/docket-tui", "argv": ["/usr/bin/docket-tui", "--x"]}


def test_ordinary_commands_are_unchanged(isolated, capsys):
    with pytest.raises(SystemExit) as version:
        cli.main(["--version"])
    assert version.value.code == 0
    assert "docket" in capsys.readouterr().out
    with pytest.raises(SystemExit) as bad:
        cli.main(["no-such-command"])
    assert bad.value.code == 2


def test_the_cli_still_runs_a_real_command(isolated, tmp_path, capsys):
    ledger = tmp_path / "ledger.jsonl"
    ledger.write_text("")
    assert cli.main(["ledger", "list", str(ledger)]) == 0
    assert "empty" in capsys.readouterr().out
