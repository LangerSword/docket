"""Open the other Docket programs from the one `docket` command.

    docket            the terminal UI
    docket tui ...    the terminal UI, with its own flags
    docket app        the desktop app
    docket <command>  the CLI, as always

The TUI and the desktop app are separate native binaries. This finds them and hands the terminal over;
it never imports or re-implements them.
"""
from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Callable, Sequence

ROOT = Path(__file__).resolve().parent.parent

# Where a binary is looked for after $PATH: a user install, then this repository's own build output.
TUI_NAME = "docket-tui"
APP_NAME = "docket-desktop"
EXTRA_DIRS: dict[str, tuple[Path, ...]] = {
    TUI_NAME: (Path.home() / ".local" / "bin", ROOT / "build"),
    APP_NAME: (
        Path.home() / ".local" / "bin",
        ROOT / "desktop-native" / "target" / "release",
        ROOT / "desktop" / "src-tauri" / "target" / "release",
    ),
}

HINTS = {
    TUI_NAME: "the terminal UI is not installed. Build it with `make tui-install` (needs Go), "
              "or run `make tui` and use build/docket-tui.",
    APP_NAME: "the desktop app is not installed. Build it with "
              "`cargo build --release --manifest-path desktop-native/Cargo.toml` "
              "and put target/release/docket-desktop on your PATH.",
}


def find_binary(name: str, which: Callable[[str], str | None] | None = None) -> str | None:
    """$PATH first, then the usual install and build directories."""
    exe = name + (".exe" if os.name == "nt" else "")
    found = (which or shutil.which)(name)
    if found:
        return found
    for directory in EXTRA_DIRS.get(name, ()):
        candidate = directory / exe
        if candidate.is_file() and os.access(candidate, os.X_OK):
            return str(candidate)
    return None


def _exec(path: str, args: Sequence[str]) -> int:
    """Replace this process where the OS allows it, so Ctrl+C and the terminal belong to the program."""
    if os.name == "nt":
        return subprocess.call([path, *args])
    os.execv(path, [path, *args])
    return 0  # unreachable: execv does not return


def launch(
    name: str,
    args: Sequence[str] = (),
    *,
    which: Callable[[str], str | None] | None = None,
    exec_fn: Callable[[str, Sequence[str]], int] | None = None,
) -> int:
    # Resolved here, not as default arguments: a default is bound once at import, which would make
    # `_exec` impossible to replace and a test would exec over the test runner.
    path = find_binary(name, which or shutil.which)
    if path is None:
        print(f"docket: {HINTS[name]}", file=sys.stderr)
        return 2
    return (exec_fn or _exec)(path, list(args))


def launch_tui(args: Sequence[str] = (), **kwargs) -> int:
    return launch(TUI_NAME, args, **kwargs)


def launch_app(args: Sequence[str] = (), **kwargs) -> int:
    return launch(APP_NAME, args, **kwargs)
