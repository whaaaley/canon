#!/usr/bin/env bash
set -euo pipefail
[ "$#" -ge 2 ] && [ "$#" -le 3 ] || { echo "usage: scripts/bench-compare.sh <alint> <ast-grep> [project]" >&2; exit 2; }
alint=$(realpath "$1")
astgrep=$(realpath "$2")
project=$(realpath "${3:-.}")
cd "$(dirname "$0")/.."

# Times canon at CANON_REF, the newest tag by default, against alint and ast-grep on the shared checks, BENCH_RUNS times each (15 by default).
# It refuses to start while the one-minute load is above 1.5, unless BENCH_ANY_LOAD=1 is set.
work=$(mktemp -d)
trap 'git worktree remove --force "$work/canon-src" 2>/dev/null; rm -rf "$work"' EXIT
git worktree add -q --detach "$work/canon-src" "${CANON_REF:-$(git describe --tags --abbrev=0)}"
(cd "$work/canon-src" && go build -o "$work/canon" .)
go build -o "$work/compare" ./src/compare
"$work/compare" "${BENCH_RUNS:-15}" "$work/canon" "$alint" "$astgrep" "$project"
