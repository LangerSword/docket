"""The install page and the landing page's one-liner must stay true to the release.

The page lists exact release file names, so a version bump that forgets it would ship dead links. These
checks tie it to VERSION, to the names scripts/release.py really produces, and to the one-liner on the
landing page.
"""
from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
VERSION = (ROOT / "VERSION").read_text().strip()
LANDING = (ROOT / "docs" / "index.html").read_text()
INSTALL = (ROOT / "docs" / "install" / "index.html").read_text()
ONE_LINER = "curl -fsSL https://raw.githubusercontent.com/LangerSword/docket/main/install.sh | sh"

# The names scripts/release.py builds (see its f-strings), with the version filled in.
ASSET_PATTERNS = [
    rf"docket-tui_{re.escape(VERSION)}_(linux|darwin|windows)_(amd64|arm64)\.(tar\.gz|zip)",
    rf"docket-desktop_{re.escape(VERSION)}_(linux|darwin)_(amd64|arm64)\.tar\.gz",
    rf"docket-desktop_{re.escape(VERSION)}_windows_amd64\.zip",
    rf"docket-portable_{re.escape(VERSION)}_windows_amd64\.zip",
    rf"docket_{re.escape(VERSION)}\.pyz",
    rf"docket-{re.escape(VERSION)}-py3-none-any\.whl",
    rf"docket(-desktop)?_{re.escape(VERSION)}_(amd64|arm64)\.deb",
]


def linked_assets() -> list[tuple[str, str]]:
    return re.findall(r"/releases/download/v([0-9.]+)/([^\"\s<]+)", INSTALL)


def test_the_page_names_the_current_version():
    assert f'<strong id="release-version">{VERSION}</strong>' in INSTALL
    assert f"releases/tag/v{VERSION}" in INSTALL


def test_every_download_link_is_this_version_and_a_real_asset_name():
    found = linked_assets()
    assert len(found) >= 16, "the page lists the terminal UI, the desktop app, the CLI and the packages"
    for version, name in found:
        assert version == VERSION, f"{name} points at v{version}, the release is v{VERSION}"
        assert any(re.fullmatch(p, name) for p in ASSET_PATTERNS), f"{name} is not a name scripts/release.py produces"


def test_the_page_covers_every_platform_the_release_builds():
    names = {n for _, n in linked_assets()}
    for goos, goarch in [("linux", "amd64"), ("linux", "arm64"), ("darwin", "amd64"), ("darwin", "arm64"), ("windows", "amd64")]:
        assert any(n.startswith("docket-tui_") and f"_{goos}_{goarch}." in n for n in names), (goos, goarch, "tui")
        assert any(n.startswith("docket-desktop_") and f"_{goos}_{goarch}." in n for n in names), (goos, goarch, "desktop")
    assert any(n.startswith("docket-portable_") for n in names)


def test_the_one_liner_is_the_same_everywhere():
    assert ONE_LINER in INSTALL
    assert LANDING.count(ONE_LINER) >= 3, "the hero button, the install block and its copy button"
    assert f"data-copy='{ONE_LINER}'" in LANDING


def test_the_landing_page_leads_to_the_install_page():
    assert 'href="install/"' in LANDING


def test_every_in_page_link_has_a_target():
    ids = set(re.findall(r'\bid="([^"]+)"', INSTALL))
    for target in re.findall(r'href="#([^"]+)"', INSTALL):
        assert target in ids, f"#{target} has no section"


def test_nothing_unpublished_is_promised():
    # Homebrew, Scoop and winget have no tap, bucket or entry yet; the page must not show an install command.
    for command in ("brew install", "scoop install", "winget install", "pip install docket", "pipx install docket"):
        assert command not in INSTALL, f"{command!r} would not work yet"
    assert "PowerShell script is untested" in INSTALL, "the Windows script is unverified and the page says so"
    assert "install.ps1" not in INSTALL, "the page sends Windows users to the portable zip, which needs no script"
