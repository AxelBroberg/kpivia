#!/usr/bin/env bash
# Runs every Go native fuzz target for a short time (default 20s each).
#
#   scripts/fuzz.sh [fuzztime]      e.g. scripts/fuzz.sh 2m
#
# Targets are discovered from `func FuzzXxx(f *testing.F)` in _test.go files, so
# new targets run in CI without editing this script. A failing input is written
# to testdata/fuzz/ of its package: commit it as a regression test.
set -euo pipefail

fuzztime="${1:-20s}"
cd "$(dirname "$0")/.."

status=0
while IFS=: read -r file name; do
  pkg="./$(dirname "$file")"
  echo "::group::fuzz $pkg $name ($fuzztime)"
  go test -run='^$' -fuzz="^${name}\$" -fuzztime="$fuzztime" "$pkg" || status=1
  echo "::endgroup::"
done < <(grep -rEo --include='*_test.go' '^func Fuzz[A-Za-z0-9_]+' internal cmd | sed -E 's/^([^:]+):func (.+)$/\1:\2/' | sort -u)
exit $status
