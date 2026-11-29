"""`docket install` and `docket doctor`: put the desktop app in the menu, and say what is installed.

The programs themselves arrive from a package, an archive or the installer script. These two
commands cover what those cannot: a menu entry that points at wherever the binary really is, and one
place to see which of the three programs a machine has and which versions.
"""
from __future__ import annotations

import importlib.resources
import os
import platform
import shutil
import subprocess
import sys
from pathlib import Path

from . import __version__
from .launch import APP_NAME, TUI_NAME, find_binary

APP_ID = "in.langersword.Docket"


def _desktop_entry(exec_path: str) -> str:
    return (
        "[Desktop Entry]\n"
        "Type=Application\n"
        "Name=Docket\n"
        "GenericName=Release decision room\n"
        "Comment=Audit every experiment in a release, then ship or refuse\n"
        f"Exec={exec_path}\n"
        f"Icon={APP_ID}\n"
        "Terminal=false\n"
        "Categories=Development;\n"
        "Keywords=flagsmith;experiment;release;feature-flag;\n"
        "StartupNotify=true\n"
        f"StartupWMClass={APP_ID}\n"
    )


def _icon_bytes() -> bytes:
    return importlib.resources.files("docket").joinpath("data", f"{APP_ID}.png").read_bytes()


def _paths(prefix: Path) -> tuple[Path, Path]:
    return (prefix / "share" / "applications" / f"{APP_ID}.desktop",
            prefix / "share" / "icons" / "hicolor" / "512x512" / "apps" / f"{APP_ID}.png")


def default_prefix() -> Path:
    data = os.environ.get("XDG_DATA_HOME")
    return Path(data).parent if data and Path(data).name == "share" else Path.home() / ".local"


def cmd_install(args, _cfg) -> int:
    prefix = Path(args.prefix).expanduser() if args.prefix else default_prefix()
    entry, icon = _paths(prefix)
    if args.uninstall:
        removed = [p for p in (entry, icon) if p.exists()]
        for path in removed:
            path.unlink()
            print(f"removed {path}")
        if not removed:
            print("nothing to remove")
        return 0
    if platform.system() != "Linux":
        print(f"docket install adds a menu entry on Linux. On {platform.system()}, "
              "install the desktop app with Homebrew or Scoop (see INSTALL.md), or run `docket app`.", file=sys.stderr)
        return 2
    binary = find_binary(APP_NAME)
    if binary is None:
        print(f"docket: {APP_NAME} is not installed, so there is nothing to add to the menu. "
              "Install it first: `install.sh --components desktop`, or the docket-desktop package.", file=sys.stderr)
        return 2
    exec_path = str(Path(binary).resolve())
    if any(c in exec_path for c in "\n\r"):
        print("docket: refusing a binary path with a newline in it", file=sys.stderr)
        return 2
    entry.parent.mkdir(parents=True, exist_ok=True)
    icon.parent.mkdir(parents=True, exist_ok=True)
    # Spaces and quotes in Exec must be escaped by the desktop-entry spec.
    quoted = '"' + exec_path.replace("\\", "\\\\").replace('"', '\\"') + '"' if any(c in exec_path for c in ' "\\') else exec_path
    entry.write_text(_desktop_entry(quoted))
    icon.write_bytes(_icon_bytes())
    print(f"installed {entry}")
    print(f"installed {icon}")
    print(f"launches {exec_path}")
    update = shutil.which("update-desktop-database")
    if update:
        subprocess.run([update, str(entry.parent)], capture_output=True, check=False)
    return 0


def _version_of(path: str, name: str) -> str:
    """What `--version` says, or why it says nothing. An older build predates the flag, and the
    old Tauri app (also called docket-desktop) tries to open a window instead of answering."""
    try:
        out = subprocess.run([path, "--version"], capture_output=True, text=True, timeout=10,
                             env=dict(os.environ, DISPLAY="", WAYLAND_DISPLAY=""))
    except (OSError, subprocess.TimeoutExpired) as exc:
        return f"cannot run: {exc}"
    first = (out.stdout or "").strip().splitlines()
    if out.returncode == 0 and first and first[0].startswith(name):
        return first[0]
    return "an older build that does not answer --version; reinstall to update it"


def cmd_doctor(_args, _cfg) -> int:
    """Print what is installed. Never prints a secret: environment variables are named, not shown."""
    print(f"docket {__version__}   python {platform.python_version()}   {platform.system()} {platform.machine()}")
    print(f"  cli      {Path(sys.argv[0]).resolve() if sys.argv and sys.argv[0] else '(module)'}")
    for name in (TUI_NAME, APP_NAME):
        path = find_binary(name)
        print(f"  {name.removeprefix('docket-'):<8} " + (f"{path}   {_version_of(path, name)}" if path else "not installed"))
    entry, _icon = _paths(default_prefix())
    print(f"  menu     {entry if entry.exists() else 'no menu entry (docket install adds one)'}")
    config = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / "docket" / "config.json"
    ledger = Path(os.environ.get("DOCKET_LEDGER") or
                  Path(os.environ.get("XDG_DATA_HOME") or Path.home() / ".local" / "share") / "docket" / "ledger.jsonl")
    print(f"  profiles {config} ({'exists' if config.exists() else 'not created yet'})")
    print(f"  ledger   {ledger} ({'exists' if ledger.exists() else 'not created yet'})")
    names = ("DOCKET_BASE", "DOCKET_ENV", "DOCKET_TOKEN", "DOCKET_SIGNING_KEY", "DOCKET_API")
    print("  env      " + ", ".join(f"{n}={'set' if os.environ.get(n) else '-'}" for n in names))
    return 0
