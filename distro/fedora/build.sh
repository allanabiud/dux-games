#!/bin/sh
# Builds an .rpm for the release it runs on: build.sh <version> <output folder>
set -eu
here=$(realpath "$(dirname "$0")")
rpmbuild -bb --define "app_version $1" --define "checkout $(realpath "$here/../..")" \
	--define "_rpmdir $(realpath "$2")" --define '_build_name_fmt %%{NAME}-%%{VERSION}-%%{RELEASE}.%%{ARCH}.rpm' "$here/dux-games.spec"
