#!/usr/bin/env bash
# Bring every open Dependabot pull request that's behind main up to date (refresh-from-main.sh), so
# one whose CI ran against an older main, or failed because of it, runs again and can merge.
#
# Usage: GH_REPO=owner/repo refresh-stale.sh
set -euo pipefail

: "${GH_REPO:?}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
main="$(gh api "repos/${GH_REPO}/git/ref/heads/main" --jq '.object.sha')"
gh api "repos/${GH_REPO}/pulls?state=open&per_page=100" --paginate \
  --jq '.[] | select(.user.login == "dependabot[bot]" and .base.ref == "main") | [.number, .head.ref, .head.sha] | @tsv' |
  while IFS=$'\t' read -r number branch head; do
    status="$(gh api "repos/${GH_REPO}/compare/${head}...${main}" --jq '.status')"
    if [[ "${status}" == ahead || "${status}" == diverged ]]; then
      echo "#${number}: $(bash "${here}/refresh-from-main.sh" "${branch}")"
    else
      echo "#${number} is up to date with main."
    fi
  done
