#!/usr/bin/env bash
# Usage: check-image.sh [--platform OS/ARCH]... [--label KEY]... IMAGE
#
# Fails unless IMAGE, a pushed multi-platform image named by tag or digest,
# lists every platform and carries every label, non-empty, in each platform's
# image config. --platform and --label replace the defaults below. A tag is
# resolved to its digest once and everything is read by that digest.
set -euo pipefail

platforms=(linux/amd64 linux/arm64)
labels=(
  org.opencontainers.image.title
  org.opencontainers.image.description
  org.opencontainers.image.vendor
  org.opencontainers.image.licenses
  org.opencontainers.image.source
  org.opencontainers.image.url
  org.opencontainers.image.version
  org.opencontainers.image.revision
  org.opencontainers.image.created
)

usage() {
  sed -n 's/^# \{0,1\}//; 2,7p' "${BASH_SOURCE[0]}" >&2
  exit 2
}

error() {
  if [[ "${GITHUB_ACTIONS:-}" == true ]]; then
    printf '::error::%s\n' "$1"
  else
    printf 'error: %s\n' "$1" >&2
  fi
}

want_platforms=()
want_labels=()
image=""
while (($#)); do
  case "$1" in
    --platform)
      (($# >= 2)) || usage
      want_platforms+=("$2")
      shift 2
      ;;
    --label)
      (($# >= 2)) || usage
      want_labels+=("$2")
      shift 2
      ;;
    -h | --help) usage ;;
    -*) usage ;;
    *)
      [[ -z "${image}" ]] || usage
      image="$1"
      shift
      ;;
  esac
done
[[ -n "${image}" ]] || usage
if ((${#want_platforms[@]})); then
  platforms=("${want_platforms[@]}")
fi
if ((${#want_labels[@]})); then
  labels=("${want_labels[@]}")
fi

repository="${image%%@*}"
if [[ "${repository##*/}" == *:* ]]; then
  repository="${repository%:*}"
fi
digest="$(docker buildx imagetools inspect "${image}" --format '{{.Manifest.Digest}}')"
pinned="${repository}@${digest}"
echo "${pinned}"

raw="$(docker buildx imagetools inspect "${pinned}" --raw)"
media_type="$(jq -r '.mediaType // empty' <<<"${raw}")"
case "${media_type}" in
  application/vnd.oci.image.index.v1+json | application/vnd.docker.distribution.manifest.list.v2+json) ;;
  *)
    error "${pinned} is a single-platform image (${media_type:-no media type}), not a multi-platform index"
    exit 1
    ;;
esac

# Attestation manifests are listed as unknown/unknown and carry no image config.
listed="$(jq -r '.manifests[] | .platform | select(. != null and .os != "unknown")
  | [.os, .architecture, .variant // empty] | join("/")' <<<"${raw}")"

# .Image is keyed by platform for an index with several, and is a bare config for one.
configs="$(docker buildx imagetools inspect "${pinned}" --format '{{json .Image}}' |
  jq -c 'if has("architecture") then {([.os, .architecture, .variant // empty] | join("/")): .} else . end')"

problems=0
for platform in "${platforms[@]}"; do
  # A platform given without a variant matches any variant of it, such as linux/arm64/v8.
  key="$(jq -r --arg p "${platform}" 'keys[] | select(. == $p or startswith($p + "/"))' <<<"${configs}" | head -n 1)"
  if [[ -z "${key}" ]]; then
    error "${pinned} has no ${platform} image (it lists: $(paste -sd ' ' - <<<"${listed}"))"
    problems=$((problems + 1))
    continue
  fi
  echo "${key}"
  for label in "${labels[@]}"; do
    value="$(jq -r --arg k "${key}" --arg l "${label}" '.[$k].config.Labels[$l] // ""' <<<"${configs}")"
    if [[ -z "${value//[[:space:]]/}" ]]; then
      error "${pinned} ${key} is missing the label ${label}"
      problems=$((problems + 1))
    else
      printf '  %s=%s\n' "${label}" "${value}"
    fi
  done
done

if ((problems)); then
  error "${pinned} failed the image check with ${problems} problem(s)"
  exit 1
fi
echo "${pinned} lists ${platforms[*]} and carries all ${#labels[@]} labels on each"
