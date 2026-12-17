#!/usr/bin/env bash
# Builds the static SourcetrailDB library that the Go bindings link against.
# Needs: git, cmake, a C/C++ compiler and ar. Downloads sources from GitHub.
set -euo pipefail

REPO=https://github.com/CoatiSoftware/SourcetrailDB.git
COMMIT=28813de072e47acffc03591ba26b183f1b900f7b # v4.db25.p1, last upstream commit

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$root/.build
src=$work/SourcetrailDB
out=$root/bindings_golang/lib

if [ "$(git -C "$src" rev-parse HEAD 2>/dev/null || true)" != "$COMMIT" ]; then
	rm -rf "$src"
	git init -q "$src"
	git -C "$src" fetch -q --depth 1 "$REPO" "$COMMIT"
	git -C "$src" checkout -q --detach FETCH_HEAD
fi

# Upstream declares CMake 2.6, which CMake 4 rejects without the policy override.
cmake -S "$src" -B "$work/cmake" \
	-DCMAKE_POLICY_VERSION_MINIMUM=3.5 \
	-DCMAKE_BUILD_TYPE=Release \
	-DBUILD_EXAMPLES=OFF
cmake --build "$work/cmake" --target lib_core --parallel

# The C++ functions called by the SWIG wrapper, which cgo compiles itself.
"${CXX:-c++}" -std=c++11 -O2 -fPIC -pthread \
	-I"$src/resources_swig/include" -I"$src/core/include" \
	-I"$work/cmake/core/include" \
	-isystem "$src/external/json/include" \
	-isystem "$src/external/cpp_sqlite/include" \
	-c "$src/resources_swig/src/sourcetraildb.cpp" -o "$work/sourcetraildb.o"

mkdir -p "$out"
cp "$work/cmake/core/libsourcetraildb.a" "$work/libSourcetraildb.a"
"${AR:-ar}" rcs "$work/libSourcetraildb.a" "$work/sourcetraildb.o"
mv "$work/libSourcetraildb.a" "$out/libSourcetraildb.a"
echo "Built $out/libSourcetraildb.a"
