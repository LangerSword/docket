Name:           docket-desktop
Version:        0.1.0
Release:        1%{?dist}
Summary:        Release decisions for Flagsmith experiments
License:        MIT
URL:            https://langersword.github.io/docket/
Source0:        docket-desktop
Source1:        docket-desktop.desktop
Source2:        docket-desktop.png
Source3:        LICENSE
BuildArch:      x86_64
Requires:       webkit2gtk4.1
Requires:       gtk3
Requires:       glib2
Requires:       libsoup3

%description
Docket reads every experiment in a release, audits its wiring, refuses unsafe
releases, and writes a signed decision record. This package contains the Tauri
desktop shell.

%install
mkdir -p %{buildroot}%{_bindir}
mkdir -p %{buildroot}%{_datadir}/applications
mkdir -p %{buildroot}%{_datadir}/icons/hicolor/512x512/apps
mkdir -p %{buildroot}%{_datadir}/licenses/docket-desktop
install -Dm755 %{SOURCE0} %{buildroot}%{_bindir}/docket-desktop
install -Dm644 %{SOURCE1} %{buildroot}%{_datadir}/applications/docket-desktop.desktop
install -Dm644 %{SOURCE2} %{buildroot}%{_datadir}/icons/hicolor/512x512/apps/docket-desktop.png
install -Dm644 %{SOURCE3} %{buildroot}%{_datadir}/licenses/docket-desktop/LICENSE

%files
%{_bindir}/docket-desktop
%{_datadir}/applications/docket-desktop.desktop
%{_datadir}/icons/hicolor/512x512/apps/docket-desktop.png
%{_datadir}/licenses/docket-desktop/LICENSE

%changelog
* Sat Nov 29 2026 Lakshaya Sharma <langersword@users.noreply.github.com> - 0.1.0-1
- First package.