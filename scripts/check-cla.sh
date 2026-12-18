#!/usr/bin/env bash
# Checks that a pull request from an outside contributor carries the CLA
# statement (see CLA.md). Reads the PR author, account type and description
# from environment variables; it calls no API and needs no secrets.
#
#   PR_AUTHOR=login PR_AUTHOR_TYPE=User|Bot PR_BODY=text scripts/check-cla.sh
set -euo pipefail

author="${PR_AUTHOR:-}"
type="${PR_AUTHOR_TYPE:-}"
body="${PR_BODY:-}"

# Exempt: the copyright holder and automation accounts.
owner="AxelBroberg"
if [ -z "$author" ]; then
  echo "::error::PR author missing from the event payload"
  exit 1
fi
if [ "${author,,}" = "${owner,,}" ]; then
  echo "CLA: $author is the project owner, exempt."
  exit 0
fi
case "${author,,}" in
  dependabot\[bot\]|renovate\[bot\]|github-actions\[bot\]|release-please\[bot\]) echo "CLA: $author is an automation account, exempt."; exit 0 ;;
esac
if [ "$type" = "Bot" ] && [[ "${author,,}" == *"[bot]" ]]; then
  echo "CLA: $author is a GitHub App account, exempt."
  exit 0
fi

# The sentence from CLA.md, with any spacing or quote-block markers tolerated.
want='i have read the kpivia contributor license agreement (cla.md, version 1.0) and i agree to its terms for this contribution.'
norm=$(printf '%s' "$body" | tr -d '\r' | tr '[:upper:]' '[:lower:]' | sed -e 's/^[[:space:]>*_-]*//' -e 's/[[:space:]]\+/ /g' -e 's/[[:space:]*_]*$//')
if printf '%s\n' "$norm" | grep -Fxq -- "$want"; then
  echo "CLA: statement found for $author."
  exit 0
fi

echo "::error::CLA statement missing. Add this sentence, unchanged, to the pull request description:"
echo "I have read the Kpivia Contributor License Agreement (CLA.md, version 1.0) and I agree to its terms for this contribution."
exit 1
