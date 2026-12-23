#!/usr/bin/env bash
# Open or update a workflow's pull request with a commit GitHub signs, so the merge sweep's check
# (automated-pr.sh) lets it through. It commits <path>... as they stand in the working tree on top
# of HEAD, the main the workflow checked out, and recreates that commit through github-commit.sh
# on a scratch branch before pointing <branch> at it. Moving <branch> to main first would make
# GitHub treat its pull request as merged. With nothing to change, it closes the open pull request
# and deletes <branch>.
#
# BRANCH_TOKEN makes the commit and moves the branch, so its account is the commit's author, and a
# token other than GITHUB_TOKEN starts the pull request's checks. PR_TOKEN opens, edits or closes
# the pull request. Writes pull-request-number and pull-request-operation (created, updated,
# closed or none) to GITHUB_OUTPUT.
#
# Usage: bash scripts/release/open-automation-pr.sh <branch> <title> <body file> <labels> <path>...
set -euo pipefail

usage="usage: $0 <branch> <title> <body file> <comma-separated labels> <path>..."
if (($# < 5)); then
  echo "${usage}" >&2
  exit 2
fi
branch="$1"
title="$2"
body_file="$3"
labels="$4"
shift 4
repo="${GH_REPO:-${GITHUB_REPOSITORY:-}}"
: "${repo:?Set GH_REPO or GITHUB_REPOSITORY}" "${BRANCH_TOKEN:?}" "${PR_TOKEN:?}"
here="$(dirname "${BASH_SOURCE[0]}")"
base="$(git rev-parse HEAD)"

as_branch() { GH_TOKEN="${BRANCH_TOKEN}" "$@"; }
as_pr() { GH_TOKEN="${PR_TOKEN}" "$@"; }

result() {
  printf 'pull-request-number=%s\npull-request-operation=%s\n' "$1" "$2" | tee -a "${GITHUB_OUTPUT:-/dev/null}"
}

delete_branch() {
  as_branch gh api -X DELETE "repos/${repo}/git/refs/heads/$1" >/dev/null
}

open="$(as_pr gh pr list -R "${repo}" --head "${branch}" --base main --state open --json number --jq '.[0].number // empty')"
current="$(as_branch gh api "repos/${repo}/git/ref/heads/${branch}" --jq .object.sha 2>/dev/null)" || current=''

git add -- "$@"
if git diff --cached --quiet; then
  if [[ -n "${open}" ]]; then
    as_pr gh pr close "${open}" -R "${repo}" >/dev/null
  fi
  if [[ -n "${current}" ]]; then
    delete_branch "${branch}"
  fi
  if [[ -n "${open}" ]]; then
    result "${open}" closed
  else
    result '' none
  fi
  exit 0
fi
git -c user.name="netspeedy[bot]" -c user.email="372500979+netspeedy[bot]@users.noreply.github.com" commit -q -m "${title}"

changed=false
if [[ -z "${current}" ]] ||
  [[ "$(as_branch gh api "repos/${repo}/git/commits/${current}" --jq '"\(.tree.sha) \([.parents[].sha] | join(" "))"')" != \
    "$(git rev-parse 'HEAD^{tree}') ${base}" ]]; then
  scratch="${branch}-${GITHUB_RUN_ID:-$$}"
  as_branch gh api -X POST "repos/${repo}/git/refs" -f ref="refs/heads/${scratch}" -f sha="${base}" >/dev/null
  trap 'delete_branch "${scratch}" || echo "::warning::Could not delete the scratch branch ${scratch}." >&2' EXIT
  made="$(as_branch env GH_REPO="${repo}" bash "${here}/github-commit.sh" "${scratch}" "${base}" HEAD)"
  if [[ -n "${current}" ]]; then
    as_branch gh api -X PATCH "repos/${repo}/git/refs/heads/${branch}" -f sha="${made}" -F force=true >/dev/null
  else
    as_branch gh api -X POST "repos/${repo}/git/refs" -f ref="refs/heads/${branch}" -f sha="${made}" >/dev/null
  fi
  changed=true
fi

if [[ -n "${open}" ]]; then
  if [[ "${changed}" == true ]]; then
    as_pr gh pr edit "${open}" -R "${repo}" --title "${title}" --body-file "${body_file}" >/dev/null
    result "${open}" updated
  else
    result "${open}" none
  fi
  exit 0
fi

url="$(as_pr gh pr create -R "${repo}" --base main --head "${branch}" --title "${title}" --body-file "${body_file}")"
number="${url##*/}"
label_args=()
IFS=',' read -ra names <<<"${labels}"
for name in "${names[@]}"; do
  [[ -n "${name}" ]] && label_args+=(-f "labels[]=${name}")
done
if ((${#label_args[@]})); then
  as_pr gh api -X POST "repos/${repo}/issues/${number}/labels" "${label_args[@]}" >/dev/null
fi
result "${number}" created
