#!/usr/bin/env bash
# Usage: ./run.sh [directory to index, with its subdirectories [-all]]
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
target=$(cd "${1:-$root/example}" && pwd)

if [ ! -f "$root/bindings_golang/lib/libSourcetraildb.a" ]; then
	echo "Native library missing, run $root/scripts/build-native.sh first." >&2
	exit 1
fi

echo "Indexing $target ..."
(cd "$root" && go run ./indexer -pkgPath="$target" "${@:2}")

if ! command -v sourcetrail >/dev/null; then
	echo "Index written to $target/cg.srctrldb, but sourcetrail is not in PATH." >&2
	exit 1
fi
sourcetrail "$target/cg.srctrlprj"
