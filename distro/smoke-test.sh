#!/bin/sh
# Starts the installed package without a screen and checks that its window loads.
set -eu
home=$(mktemp -d)
export HOME="$home" XDG_RUNTIME_DIR="$home" QT_QPA_PLATFORM=offscreen
unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_CACHE_HOME
dgames version
timeout 15 dgames run > "$home/log" 2>&1 || true
cat "$home/log"
grep -q 'Configuration Loaded' "$home/log"
! grep -E 'ERROR|TypeError|ReferenceError|is not installed|unavailable' "$home/log"
