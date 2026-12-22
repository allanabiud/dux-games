# Builds the checkout it is in, see build.sh.
%global debug_package %{nil}
%global __provides_exclude_from ^%{_prefix}/lib/dgames/.*$

Name:           dux-games
Version:        %{app_version}
Release:        1%{?dist}
Summary:        Launcher for Linux and Windows games
License:        MIT AND Apache-2.0 AND BSD-3-Clause AND LGPL-3.0-only AND OFL-1.1
URL:            https://github.com/allanabiud/dux-games
Requires:       hicolor-icon-theme
Requires:       qt6-qtdeclarative
Requires:       qt6-qtsvg
Requires:       qt6-qtwayland
Recommends:     qt6-qtimageformats
Recommends:     xdg-desktop-portal
Recommends:     xz

%description
A library for Linux and Windows games with artwork, playtime and gamepad support.

%install
%{checkout}/distro/stage.sh %{buildroot} %{version} usr/share/licenses/%{name} bundle

%files
%license %{_datadir}/licenses/%{name}
%{_bindir}/dgames
%{_prefix}/lib/dgames
%{_datadir}/applications/io.github.allanabiud.DuxGames.desktop
%{_datadir}/icons/hicolor/scalable/apps/dev.duxlabs.games.svg
%{_datadir}/icons/hicolor/symbolic/apps/dev.duxlabs.games-symbolic.svg
