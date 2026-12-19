#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Runs one of canon's checks, named by the first argument.
lint() {
  test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }
  go vet ./...
  # Every switch on one of canon's own enum types names each value; regexp/syntax's enums are Go's, not canon's.
  go run github.com/nishanths/exhaustive/cmd/exhaustive@v0.18.0 -typeignore '^regexp/syntax\.' ./...
  bce
}

# Each hot file may keep at most its pinned count of bounds checks, from -d=ssa/check_bce; lower a count when a change removes some.
bce() {
  local pinned="lib/glob/glob_hot.go 3
lib/pool/pool_hot.go 1
lib/prefilter/prefilter_hot.go 15
src/check/scan_hot.go 8
src/cli/read_hot.go 5
src/engine/code/match_hot.go 31"
  local found
  found=$(go build -gcflags=-d=ssa/check_bce/debug=1 ./lib/... ./src/... 2>&1 | grep -o '[a-z/_]*_hot[a-z_]*\.go' | sed 's#^/##' | sort | uniq -c | awk '{print $2, $1}')
  awk 'NR == FNR { limit[$1] = $2; next } { if (!($1 in limit) || $2 > limit[$1]) { print $1 " has " $2 " bounds checks, pinned at " ($1 in limit ? limit[$1] : 0); bad = 1 } } END { exit bad }' <(echo "$pinned") <(echo "$found")
}

test() {
  go test ./...
}

coverage() {
  report=$(go test -cover ./lib/...)
  echo "$report"
  ! grep -v 'coverage: 100.0% of statements' <<<"$report"
}

decisions() {
  go run . check
}

# The chart is measured from the newest release: canon's row names that tag and the commit it points at.
# In CI a release tags its commit after this check runs, so there any release tag the row names is enough.
chart() {
  local results=${1:-results.json} tag version commit want
  tag=$(git describe --tags --abbrev=0)
  version=$(awk '/"tool": "canon"/ { c = 1 } c && /"version"/ { gsub(/.*: "|",?$/, ""); print; exit }' "$results")
  [ -z "${CI:-}" ] || ! git rev-parse -q --verify "refs/tags/$version" >/dev/null || tag=$version
  commit=$(awk '/"tool": "canon"/ { c = 1 } c && /"commit"/ { gsub(/.*: "|",?$/, ""); print; exit }' "$results")
  [ "$version" = "$tag" ] || { echo "$results measures canon $version, not the newest release $tag" >&2; exit 1; }
  [ "$commit" = "$(git rev-list -n 1 "$tag")" ] || { echo "$results measures commit $commit, not $tag's" >&2; exit 1; }
  [ "$results" = results.json ] || return 0
  for svg in results-time.svg results-memory.svg results-size.svg; do
    git diff --quiet HEAD -- "$svg" || { echo "commit $svg first" >&2; exit 1; }
    want=$(git log -1 --format=%h --abbrev=7 -- "$svg")
    grep -q "$svg?v=$want\"" README.md || { echo "README.md must show $svg?v=$want" >&2; exit 1; }
  done
}

declare -F "${1:-}" >/dev/null || { echo "usage: scripts/check.sh lint|test|coverage|decisions|chart" >&2; exit 2; }
"$@"
