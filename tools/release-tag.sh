#!/usr/bin/env bash
# Print the tag to publish from this commit, or nothing if the version is out.
set -euo pipefail
version=$(sed -nE 's/^[[:space:]]*Number[[:space:]]*=[[:space:]]*"([0-9]+\.[0-9]+\.[0-9]+)"$/\1/p' internal/version/version.go)
[[ -n "$version" ]] || { echo "Missing release version" >&2; exit 1; }
tag="v$version"
if commit=$(git rev-parse -q --verify "refs/tags/$tag^{commit}"); then
  if [[ "$commit" != "$(git rev-parse HEAD)" ]]; then
    echo "$tag is already tagged at $commit"
    exit 0
  fi
  published=$(gh api "repos/$GITHUB_REPOSITORY/releases?per_page=100" \
    --jq "[.[] | select(.tag_name == \"$tag\" and (.draft | not))] | length")
  if [[ "$published" != 0 ]]; then
    echo "$tag is already published"
    exit 0
  fi
fi
echo "Releasing $tag"
echo "tag=$tag" >> "$GITHUB_OUTPUT"
