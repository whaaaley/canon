#!/usr/bin/env bash
set -euo pipefail
[ "$#" -ge 2 ] && [ "$#" -le 3 ] || { echo "usage: scripts/bench-compare.sh <alint> <ast-grep> [project]" >&2; exit 2; }
alint=$(realpath "$1")
astgrep=$(realpath "$2")
project=$(realpath "${3:-.}")
cd "$(dirname "$0")/.."

# Times canon against alint and ast-grep on the shared checks, BENCH_RUNS times each (15 by default).
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/canon" .
go build -o "$work/compare" ./src/compare
"$work/compare" "${BENCH_RUNS:-15}" "$work/canon" "$alint" "$astgrep" "$project"
