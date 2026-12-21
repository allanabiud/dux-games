#!/bin/sh
# Puts what a package contains under a folder: stage.sh <root> <version> <license folder> [bundle]
# "bundle" adds dux-qt-runtime, for distros without a package of it. It uses private Qt APIs, so it has to be built on
# the distro it is for.
set -eu
root=$1 version=$2 licenses=$root/$3 bundle=${4:-}
cd "$(dirname "$0")/.."

make VERSION="$version"
make install DESTDIR="$root" PREFIX=/usr

install -Dm644 LICENSE "$licenses/LICENSE"
install -Dm644 dux-qml-common/LICENSE "$licenses/dux-qml-common/LICENSE"
(cd dux-qml-common/DCommon/assets/fonts && find . -name LICENSE -o -name OFL.txt) | while read -r file; do
	install -Dm644 "dux-qml-common/DCommon/assets/fonts/$file" "$licenses/fonts/$file"
done
(cd core && go list -tags withshell -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/dgames) | sort -u |
	while read -r module dir; do
		for file in "$dir"/LICENSE* "$dir"/NOTICE*; do
			[ ! -f "$file" ] || install -Dm644 "$file" "$licenses/go/$module/${file##*/}"
		done
	done

[ "$bundle" = bundle ] || exit 0

# Only what the UI imports, which keeps the package's dependencies few.
make -C core qtruntime QTRUNTIME_FLAGS="-DDISTRIBUTOR=dux-games-package -DCMAKE_SKIP_RPATH=ON -DVENDOR_CPPTRACE=ON -DX11=OFF -DI3=OFF \
	-DHYPRLAND=OFF -DBLUETOOTH=OFF -DNETWORK=OFF -DSERVICE_STATUS_NOTIFIER=OFF -DSERVICE_PIPEWIRE=OFF -DSERVICE_MPRIS=OFF \
	-DSERVICE_PAM=OFF -DSERVICE_POLKIT=OFF -DSERVICE_GREETD=OFF -DSERVICE_UPOWER=OFF -DSERVICE_NOTIFICATIONS=OFF"
install -Dm755 core/internal/qtruntimeembed/lib/libdux-qt-runtime.so.0 "$root/usr/lib/dgames/libdux-qt-runtime.so.0"
install -Dm644 -t "$licenses/dux-qt-runtime" dux-qt-runtime/LICENSE dux-qt-runtime/LICENSE-GPL
install -Dm644 core/build/dux-qt-runtime/_deps/cpptrace-src/LICENSE "$licenses/cpptrace/LICENSE"
