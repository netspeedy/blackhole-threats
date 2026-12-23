#!/usr/bin/env bash
# Push a built Pages site as the pages-snapshot branch, but only over the snapshot it was built
# from.
#
# Deploy Pages Site restores the snapshot, rebuilds the site around its APT repository and pushes
# the result back. Publish Signed Debian Repository can push a newer repository in between, and a
# plain force push would put the older one back. So the push only replaces the commit the run
# restored. When the branch has moved, the newer snapshot's repository, keyring files and
# metadata replace the site's own and the push is tried again against the new commit. It prints
# the commit it pushed.
#
# It needs GH_TOKEN and GITHUB_REPOSITORY, or PAGES_SNAPSHOT_REMOTE for any other remote.
#
# Usage: bash scripts/push-pages-snapshot.sh <site directory> <restored commit, or empty> <message>
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <site directory> <restored commit, or empty> <message>" >&2
  exit 2
fi

site="$(cd "$1" && pwd)"
expected="$2"
message="$3"
remote="${PAGES_SNAPSHOT_REMOTE:-https://x-access-token:${GH_TOKEN:?GH_TOKEN is required}@github.com/${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}.git}"
attempts=5

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

# The paths the APT publish owns; everything else in the site is this run's build.
apt_paths() {
  find "$1" -mindepth 1 -maxdepth 1 \( -name dists -o -name pool \
    -o -name 'blackhole-threats-archive-keyring.*' -o -name website-metadata.json \) -print
}

for attempt in $(seq 1 "${attempts}"); do
  snapshot="${work}/snapshot-${attempt}"
  git init -q "${snapshot}"
  git -C "${snapshot}" checkout -q --orphan pages-snapshot
  git -C "${snapshot}" config user.name "netspeedy[bot]"
  git -C "${snapshot}" config user.email "372500979+netspeedy[bot]@users.noreply.github.com"
  cp -a "${site}/." "${snapshot}/"
  git -C "${snapshot}" add --all
  git -C "${snapshot}" commit -qm "${message}"
  if git -C "${snapshot}" push -q --force-with-lease="refs/heads/pages-snapshot:${expected}" \
    "${remote}" HEAD:refs/heads/pages-snapshot; then
    git -C "${snapshot}" rev-parse HEAD
    exit 0
  fi

  git -C "${snapshot}" fetch -q --depth 1 "${remote}" pages-snapshot
  expected="$(git -C "${snapshot}" rev-parse FETCH_HEAD)"
  echo "pages-snapshot moved to ${expected} since it was restored; taking its APT repository and trying again" >&2
  newer="${work}/newer-${attempt}"
  mkdir -p "${newer}"
  git -C "${snapshot}" archive FETCH_HEAD | tar -x -C "${newer}"
  apt_paths "${site}" | xargs rm -rf
  apt_paths "${newer}" | xargs -I{} cp -a {} "${site}/"
done

echo "pages-snapshot kept moving; gave up after ${attempts} attempts" >&2
exit 1
