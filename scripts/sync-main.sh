#!/usr/bin/env bash
# Bring the current branch up to date with origin/main and resolve conflicts in
# generated files by regenerating them. Use this instead of hand-resolving
# internal/api/gen/*.gen.go, sqlc models, go.sum or lockfiles.
#
#   scripts/sync-main.sh
#
# It merges origin/main (a merge commit is fine: PRs are squash-merged). If the
# only conflicts are in generated files, it takes main's version of them, runs
# `make generate` (and tidies go.sum / pnpm-lock.yaml), and commits. If any
# source file still conflicts, it stops and leaves the merge for you to finish.
set -euo pipefail

git fetch -q origin main
if git merge --no-edit origin/main >/dev/null 2>&1; then
  echo "merged cleanly"
  exit 0
fi

generated='(\.gen\.(go|ts)$|^go\.sum$|^tools/go\.sum$|^web/pnpm-lock\.yaml$)'
conflicts=$(git diff --name-only --diff-filter=U)
sources=$(echo "$conflicts" | grep -Ev "$generated" || true)
if [ -n "$sources" ]; then
  echo "source files conflict, resolve them by hand, then run make generate:" >&2
  echo "$sources" >&2
  exit 1
fi

for f in $conflicts; do git checkout --ours -- "$f" 2>/dev/null || true; done
# During a merge, "ours" is this branch; main's version is "theirs". Take main's
# copy, then regenerate so this branch's spec/query changes are applied on top.
for f in $conflicts; do git checkout --theirs -- "$f"; done
git add -- $conflicts

make generate
go mod tidy
(cd tools && go mod tidy)
if echo "$conflicts" | grep -q '^web/pnpm-lock.yaml$'; then
  (cd web && pnpm install --lockfile-only)
fi
git add -A
git commit -q --no-edit
echo "merged main; regenerated: $(echo "$conflicts" | tr '\n' ' ')"
