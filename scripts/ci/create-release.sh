#!/bin/bash
set -euo pipefail

SERIES=v0.3

if [ -z "${GITHUB_SHA:-}" ]; then
  echo "GITHUB_SHA is not set" >&2
  exit 1
fi

PREV_TAG=$(git describe --tags --match 'v*' --abbrev=0 2>/dev/null || true)
LAST_TAG=$(git tag -l "$SERIES.*" --sort=-version:refname | awk -v prefix="$SERIES." '
  !found && substr($0, length(prefix) + 1) ~ /^(0|[1-9][0-9]*)$/ { print; found = 1 }
')
if [ -n "$LAST_TAG" ]; then
  PATCH=$(( ${LAST_TAG#"$SERIES."} + 1 ))
else
  PATCH=0
fi
TAG="$SERIES.$PATCH"

RANGE="${PREV_TAG:+$PREV_TAG..HEAD}"
NOTES=$(git log ${RANGE:-HEAD} --oneline)

NOTES=${NOTES:-$(git log -1 HEAD --oneline)}

gh release create "$TAG" --target "$GITHUB_SHA" --title "Release $TAG" --notes "$NOTES"
