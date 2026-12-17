#!/usr/bin/env bash
# Make a commit on a GitHub branch through GitHub's createCommitOnBranch API, so that GitHub signs
# it and it counts as automated (automated-only.sh). It copies <commit>'s changes and message
# onto <branch>, which must still point at <head>, and prints the new commit. The author is the
# account GH_TOKEN belongs to, and a token other than GITHUB_TOKEN starts workflows as a push
# would. Exits 3 when <branch> has moved on from <head>, so the caller can start again.
#
# The API only writes ordinary files, so a commit that adds anything else or changes a file's
# mode is refused, and the new commit's tree must match <commit>'s.
#
# Usage: bash scripts/release/github-commit.sh <branch> <head> <commit>
set -euo pipefail

usage="usage: $0 <branch> <head> <commit>"
branch="${1:?${usage}}"
head="${2:?${usage}}"
commit="$(git rev-parse --verify "${3:?${usage}}^{commit}")"
repo="${GH_REPO:-${GITHUB_REPOSITORY:-}}"
if [[ -z "${repo}" ]]; then
  echo "::error::Set GH_REPO or GITHUB_REPOSITORY to the repository to commit to." >&2
  exit 1
fi
parent="$(git rev-parse --verify "${commit}^1")"
if git rev-parse -q --verify "${commit}^2" >/dev/null; then
  echo "::error::${commit} is a merge, which GitHub's API can't make." >&2
  exit 1
fi

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
: >"${work}/additions"
: >"${work}/deletions"

git diff-tree -r -z --no-renames --raw "${parent}" "${commit}" >"${work}/changes"
while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
  read -r old_mode new_mode _ blob status <<<"${meta#:}"
  case "${status}:${old_mode}:${new_mode}" in
  A:000000:100644 | M:100644:100644 | M:100755:100755)
    git cat-file blob "${blob}" | base64 | tr -d '\r\n' >"${work}/contents"
    jq -cn --arg path "${path}" --rawfile contents "${work}/contents" \
      '{path: $path, contents: $contents}' >>"${work}/additions"
    ;;
  D:100644:000000 | D:100755:000000)
    jq -cn --arg path "${path}" '{path: $path}' >>"${work}/deletions"
    ;;
  *)
    echo "::error::${commit} changes ${path} (${status}, mode ${old_mode} to ${new_mode}) in a way GitHub's API can't." >&2
    exit 1
    ;;
  esac
done <"${work}/changes"

jq -n \
  --arg repo "${repo}" \
  --arg branch "${branch}" \
  --arg head "${head}" \
  --arg headline "$(git log -1 --format=%s "${commit}")" \
  --arg body "$(git log -1 --format=%b "${commit}")" \
  --slurpfile additions "${work}/additions" \
  --slurpfile deletions "${work}/deletions" '{
    query: "mutation($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input: $input) { commit { oid tree { oid } } } }",
    variables: {input: {
      branch: {repositoryNameWithOwner: $repo, branchName: $branch},
      expectedHeadOid: $head,
      message: ({headline: $headline} + (if $body == "" then {} else {body: $body} end)),
      fileChanges: {additions: $additions, deletions: $deletions}
    }}
  }' >"${work}/request.json"

if ! response="$(gh api graphql --input "${work}/request.json" 2>&1)"; then
  if grep -q 'Expected branch to point to' <<<"${response}"; then
    echo "${branch} has moved on from ${head}." >&2
    exit 3
  fi
  echo "::error::GitHub refused the commit on ${branch}: $(tail -n1 <<<"${response}" | cut -c1-500)" >&2
  exit 1
fi

made="$(jq -r '.data.createCommitOnBranch.commit.oid // empty' <<<"${response}")"
tree="$(jq -r '.data.createCommitOnBranch.commit.tree.oid // empty' <<<"${response}")"
if [[ -z "${made}" ]]; then
  echo "::error::GitHub didn't say what it committed on ${branch}: ${response}" >&2
  exit 1
fi
if [[ "${tree}" != "$(git rev-parse "${commit}^{tree}")" ]]; then
  echo "::error::GitHub committed ${made} on ${branch}, but its files differ from ${commit}'s." >&2
  exit 1
fi
echo "${made}"
