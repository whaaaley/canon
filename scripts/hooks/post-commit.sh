#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

# canon has no parity.toml: check each sibling that compares itself with canon.
for sibling in ../via ../parity; do
  [ -f "$sibling/parity.toml" ] || continue
  echo "parity: $sibling"
  (cd "$sibling" && parity check --skip-missing) || true
done
