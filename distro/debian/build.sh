#!/bin/sh
# Builds a .deb for the release it runs on: build.sh <version> <output folder>
set -eu
version=$1 out=$(realpath "$2")
here=$(realpath "$(dirname "$0")")
arch=$(dpkg --print-architecture)
. /etc/os-release

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
root=$work/root
"$here/../stage.sh" "$root" "$version" usr/share/doc/dux-games/licenses bundle
cp "$root/usr/share/doc/dux-games/licenses/LICENSE" "$root/usr/share/doc/dux-games/copyright"

mkdir -p "$work/debian" "$root/DEBIAN"
printf 'Source: dux-games\n\nPackage: dux-games\nArchitecture: any\n' > "$work/debian/control"
libraries=$(cd "$work" && dpkg-shlibdeps -O "$root/usr/lib/dgames/libdux-qt-runtime.so.0" | sed -n 's/^shlibs:Depends=//p')
[ -n "$libraries" ]
sed -e "s/@VERSION@/$version-1~$ID$VERSION_ID/" -e "s/@ARCH@/$arch/" -e "s/@LIBRARIES@/$libraries/" \
	"$here/control" > "$root/DEBIAN/control"
dpkg-deb --build --root-owner-group "$root" "$out/dux-games_${version}_$ID${VERSION_ID}_$arch.deb"
