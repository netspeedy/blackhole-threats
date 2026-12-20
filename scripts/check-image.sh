#!/usr/bin/env bash
# Usage: check-image.sh [--platform OS/ARCH]... [--label KEY]...
#                       [--expect-version V] [--expect-revision R] [--annotations] IMAGE
#
# Fails unless IMAGE, a pushed multi-platform image named by tag or digest,
# lists every platform and carries every label, non-empty, in each platform's
# image config. --platform and --label replace the defaults below.
# --expect-version and --expect-revision also require those labels to hold
# exactly V and R, so a placeholder fails. --annotations requires the index
# and each platform's manifest to carry the same labels as annotations. A tag
# is resolved to its digest once and everything is read by that digest.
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
  sed -n 's/^# \{0,1\}//; 2,11p' "${BASH_SOURCE[0]}" >&2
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
expect_version=""
expect_revision=""
annotations=false
image=""
while (($#)); do
  case "$1" in
    --platform | --label | --expect-version | --expect-revision)
      (($# >= 2)) && [[ -n "$2" ]] || usage
      case "$1" in
        --platform) want_platforms+=("$2") ;;
        --label) want_labels+=("$2") ;;
        --expect-version) expect_version="$2" ;;
        --expect-revision) expect_revision="$2" ;;
      esac
      shift 2
      ;;
    --annotations)
      annotations=true
      shift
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
manifests="$(jq -c '[.manifests[] | select(.platform != null and .platform.os != "unknown")
  | {key: ([.platform.os, .platform.architecture, .platform.variant // empty] | join("/")), value: .digest}]
  | from_entries' <<<"${raw}")"
index_annotations="$(jq -c '.annotations // {}' <<<"${raw}")"

# .Image is keyed by platform for an index with several, and is a bare config for one.
configs="$(docker buildx imagetools inspect "${pinned}" --format '{{json .Image}}' |
  jq -c 'if has("architecture") then {([.os, .architecture, .variant // empty] | join("/")): .} else . end')"

problems=0
problem() {
  error "${pinned} $1"
  problems=$((problems + 1))
}

# expect LABEL VALUE WANT: a label that must hold one exact value. A missing
# label in the list has been reported already.
expect() {
  if [[ -z "$3" || "$2" == "$3" ]]; then
    return
  fi
  if [[ -n "$2" ]]; then
    problem "${key} has the label $1=$2, expected $3"
  elif [[ " ${labels[*]} " != *" $1 "* ]]; then
    problem "${key} is missing the label $1, expected $3"
  fi
}

reported_index=" "
for platform in "${platforms[@]}"; do
  # A platform given without a variant matches any variant of it, such as linux/arm64/v8.
  key="$(jq -r --arg p "${platform}" 'keys[] | select(. == $p or startswith($p + "/"))' <<<"${configs}" | head -n 1)"
  if [[ -z "${key}" ]]; then
    problem "has no ${platform} image (it lists: $(jq -r 'keys | join(" ")' <<<"${manifests}"))"
    continue
  fi
  echo "${key}"
  manifest_annotations="{}"
  if [[ "${annotations}" == true ]]; then
    manifest_digest="$(jq -r --arg k "${key}" '.[$k] // empty' <<<"${manifests}")"
    if [[ -z "${manifest_digest}" ]]; then
      problem "lists no manifest for ${key}"
    else
      manifest_annotations="$(docker buildx imagetools inspect "${repository}@${manifest_digest}" --raw | jq -c '.annotations // {}')"
    fi
  fi
  for label in "${labels[@]}"; do
    value="$(jq -r --arg k "${key}" --arg l "${label}" '.[$k].config.Labels[$l] // ""' <<<"${configs}")"
    if [[ -z "${value//[[:space:]]/}" ]]; then
      problem "${key} is missing the label ${label}"
      continue
    fi
    printf '  %s=%s\n' "${label}" "${value}"
    if [[ "${annotations}" == true ]]; then
      got="$(jq -r --arg l "${label}" '.[$l] // ""' <<<"${manifest_annotations}")"
      if [[ "${got}" != "${value}" ]]; then
        problem "${key}'s manifest annotation ${label} is \"${got}\", not the label's \"${value}\""
      fi
      got="$(jq -r --arg l "${label}" '.[$l] // ""' <<<"${index_annotations}")"
      if [[ "${got}" != "${value}" && "${reported_index}" != *" ${label} "* ]]; then
        problem "index annotation ${label} is \"${got}\", not ${key}'s label \"${value}\""
        reported_index+="${label} "
      fi
    fi
  done
  expect org.opencontainers.image.version \
    "$(jq -r --arg k "${key}" '.[$k].config.Labels["org.opencontainers.image.version"] // ""' <<<"${configs}")" \
    "${expect_version}"
  expect org.opencontainers.image.revision \
    "$(jq -r --arg k "${key}" '.[$k].config.Labels["org.opencontainers.image.revision"] // ""' <<<"${configs}")" \
    "${expect_revision}"
done

if ((problems)); then
  error "${pinned} failed the image check with ${problems} problem(s)"
  exit 1
fi
checked="carries all ${#labels[@]} labels on each"
if [[ -n "${expect_version}${expect_revision}" ]]; then
  checked+=", with the expected version and revision"
fi
if [[ "${annotations}" == true ]]; then
  checked+=", matched by the index and manifest annotations"
fi
echo "${pinned} lists ${platforms[*]} and ${checked}"
