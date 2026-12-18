#!/usr/bin/env bash
# Checks that hand-written Go, TS/TSX and MJS files carry the SPDX copyright and
# licence lines (see NOTICE). Generated files, test data and the shadcn/ui
# components keep their own notices. Run with --fix to add missing headers.
#
# Two licences coexist (ADR-0039): everything is AGPL-3.0-only except the
# directories ee/ and web/src/ee/, whose files must carry
# LicenseRef-Kpivia-Commercial (and which nobody else may carry). Both ee
# directories must contain the same LICENSE file.
set -euo pipefail
cd "$(dirname "$0")/.."
fix=false
[ "${1:-}" = "--fix" ] && fix=true
missing=0
while IFS= read -r f; do
  [ -f "$f" ] || continue
  case "$f" in
    */testdata/*|web/src/components/ui/*|*/gen/*) continue ;;
  esac
  head -5 "$f" | grep -q -E 'Code generated|DO NOT EDIT' && continue
  case "$f" in
    ee/*|web/src/ee/*) want=LicenseRef-Kpivia-Commercial ;;
    *) want=AGPL-3.0-only ;;
  esac
  if head -5 "$f" | grep -q 'SPDX-License-Identifier'; then
    if ! head -5 "$f" | grep -q "SPDX-License-Identifier: $want\$"; then
      echo "wrong licence identifier (want $want): $f"
      missing=1
    fi
    continue
  fi
  if $fix; then
    {
      if head -1 "$f" | grep -q '^#!'; then head -1 "$f"; tail -n +2 "$f" > /tmp/spdx-rest.$$; else cat "$f" > /tmp/spdx-rest.$$; fi
      printf '// SPDX-FileCopyrightText: 2026 Erik Axel Broberg\n// SPDX-License-Identifier: %s\n\n' "$want"
      cat /tmp/spdx-rest.$$
    } > /tmp/spdx-out.$$
    cp /tmp/spdx-out.$$ "$f"; rm -f /tmp/spdx-rest.$$ /tmp/spdx-out.$$
    echo "added header: $f"
  else
    echo "missing SPDX header: $f"
    missing=1
  fi
done < <(git ls-files '*.go' '*.ts' '*.tsx' '*.mjs' ':!:*.gen.*')
for d in ee web/src/ee; do
  if ! grep -q 'KPIVIA COMMERCIAL LICENSE' "$d/LICENSE" 2>/dev/null; then
    echo "missing or wrong $d/LICENSE"
    missing=1
  fi
done
if ! cmp -s ee/LICENSE web/src/ee/LICENSE; then
  echo "ee/LICENSE and web/src/ee/LICENSE differ"
  missing=1
fi
if [ "$missing" -ne 0 ]; then
  echo "Run scripts/check-spdx.sh --fix" >&2
  exit 1
fi
