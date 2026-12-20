#!/usr/bin/env bash
# Bring a Dependabot branch up to date by merging main into it, with AUTOMATION_AUTOMERGE_TOKEN so
# the push runs CI again. Dependabot rebases by itself only when its update conflicts, and it
# ignores @dependabot commands from bot accounts. The merge is marked [dependabot skip], so
# Dependabot still rebases over it when it next needs to.
#
# Usage: GH_REPO=owner/repo refresh-from-main.sh <branch>
set -euo pipefail

branch="${1:?usage: $0 <branch>}"
: "${GH_REPO:?}"
if [[ -z "${AUTOMATION_AUTOMERGE_TOKEN:-}" ]]; then
  echo "::warning::${branch} is behind main, and without AUTOMATION_AUTOMERGE_TOKEN it can't be brought up to date."
  exit 0
fi
if out="$(GH_TOKEN="${AUTOMATION_AUTOMERGE_TOKEN}" gh api -X POST "repos/${GH_REPO}/merges" \
  -f base="${branch}" -f head=main -f commit_message="Merge main into ${branch} [dependabot skip]" 2>&1)"; then
  echo "Merged main into ${branch}, so CI runs on it again."
elif grep -q 'Merge conflict' <<<"${out}"; then
  echo "${branch} conflicts with main; Dependabot rebases a conflicting update itself."
else
  echo "::warning::Couldn't merge main into ${branch}: ${out}"
fi
