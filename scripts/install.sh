#!/bin/sh
set -eu
project_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
"$project_root/scripts/build.sh"
install_directory=${SIGNALATOR_INSTALL_DIR:-"$HOME/.local/bin"}
mkdir -p "$install_directory"
install -m 0755 "$project_root/bin/signalator" "$install_directory/signalator"
printf 'Installed %s/signalator\n' "$install_directory"
