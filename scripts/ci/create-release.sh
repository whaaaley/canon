#!/bin/bash
set -euo pipefail

# Cuts a release once the checks pass, incrementing the patch within the release series.
# Tags are never moved or reused, since a module proxy or registry caches each version for good.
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

# A previous tag already at HEAD on a back-to-back deploy leaves an empty range, so the body still carries the head commit.
NOTES=${NOTES:-$(git log -1 HEAD --oneline)}

# The tag goes on the commit the checks ran on, since without --target gh tags the default branch's newest commit.
gh release create "$TAG" --target "$GITHUB_SHA" --title "Release $TAG" --notes "$NOTES"
