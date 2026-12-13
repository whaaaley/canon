#!/bin/bash
set -euo pipefail

# Cuts a release once the checks pass, incrementing the v0.2.<patch> tag from existing tags.
# Tags are never moved or reused, since a module proxy or registry caches each version for good.

if [ -z "${GITHUB_SHA:-}" ]; then
  echo "GITHUB_SHA is not set" >&2
  exit 1
fi

PREV_TAG=$(git describe --tags --match 'v*' --abbrev=0 2>/dev/null || true)
LAST_V02=$(git tag -l 'v0.2.*' --sort=-version:refname | awk 'NR==1 { print }')
if [ -n "$LAST_V02" ]; then
  PATCH=$(( ${LAST_V02#v0.2.} + 1 ))
else
  PATCH=0
fi
TAG="v0.2.$PATCH"

RANGE="${PREV_TAG:+$PREV_TAG..HEAD}"
NOTES=$(git log ${RANGE:-HEAD} --oneline)

# A previous tag already at HEAD on a back-to-back deploy leaves an empty range, so the body still carries the head commit.
NOTES=${NOTES:-$(git log -1 HEAD --oneline)}

# The tag goes on the commit the checks ran on, since without --target gh tags the default branch's newest commit.
gh release create "$TAG" --target "$GITHUB_SHA" --title "Release $TAG" --notes "$NOTES"
