# Docket for Fedora, RHEL and openSUSE: two packages from one spec.
#
#   docket          the docket command (one file, needs Python 3.11+) and docket-tui
#   docket-desktop  the native desktop window
#
# The binaries are built beforehand (scripts/release.py), so this spec only installs them and
# there is no debuginfo to extract. Build with packaging/rpm/build.sh.
%global debug_package %{nil}
%global __os_install_post %{nil}

Name:           docket
Version:        %{pkgver}
Release:        1%{?dist}
Summary:        Release decisions for Flagsmith experiments
License:        MIT
URL:            https://langersword.github.io/docket/
Source0:        docket.pyz
Source1:        docket-tui
Source2:        docket-desktop
Source3:        in.langersword.Docket.desktop
Source4:        in.langersword.Docket.png
Source5:        LICENSE
Requires:       python3 >= 3.11

%description
Docket reads every experiment in a release, audits its wiring, refuses unsafe
releases, and writes a signed decision record. This package has the docket
command and docket-tui, the terminal release room.

%package desktop
Summary:        Docket as a native desktop window
Requires:       libxkbcommon
Recommends:     docket = %{version}-%{release}
Recommends:     libwayland-client
Recommends:     libX11
Recommends:     libXcursor
Recommends:     libXi
Recommends:     libglvnd-egl

%description desktop
A native window for the Docket release room: experiments, audit, signed records.
The required glibc version is detected from the binary and declared automatically.

%install
install -Dm755 %{SOURCE0} %{buildroot}%{_bindir}/docket
install -Dm755 %{SOURCE1} %{buildroot}%{_bindir}/docket-tui
install -Dm755 %{SOURCE2} %{buildroot}%{_bindir}/docket-desktop
install -Dm644 %{SOURCE3} %{buildroot}%{_datadir}/applications/in.langersword.Docket.desktop
install -Dm644 %{SOURCE4} %{buildroot}%{_datadir}/icons/hicolor/512x512/apps/in.langersword.Docket.png
install -Dm644 %{SOURCE5} %{buildroot}%{_datadir}/licenses/docket/LICENSE

%files
%license %{_datadir}/licenses/docket/LICENSE
%{_bindir}/docket
%{_bindir}/docket-tui

%files desktop
%{_bindir}/docket-desktop
%{_datadir}/applications/in.langersword.Docket.desktop
%{_datadir}/icons/hicolor/512x512/apps/in.langersword.Docket.png

%changelog
* Sun Nov 29 2026 Lakshaya Sharma <lakshya@langersword.in> - %{pkgver}-1
- Packaged from the release archives.
