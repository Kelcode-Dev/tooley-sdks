#!/usr/bin/env bash
# Announce existing, publicly available npm versions. Never publish packages
# or create/move tags. Read tagged metadata; never execute code from tags.
set -euo pipefail

repo=Kelcode-Dev/tooley-sdks
package=@kelcode/tooley
requested_version="${REQUESTED_VERSION:-}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

if [[ -n "$requested_version" && ! "$requested_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo 'Expected a stable version in X.Y.Z form.' >&2
  exit 1
fi

git tag --list 'js/v*' --sort=version:refname > "$tmp/tags"
if [[ -n "$requested_version" ]] && ! grep -Fxq "js/v$requested_version" "$tmp/tags"; then
  echo 'Requested release tag does not exist.' >&2
  exit 1
fi

# Include drafts in the existing-release check; never overwrite or publish
# an existing draft or release. Pagination avoids missing historical releases.
gh api --paginate "repos/$repo/releases?per_page=100" --jq '.[].tag_name' > "$tmp/releases"

# Anonymous public registry metadata, not an authenticated npm response.
curl --fail --silent --show-error --retry 2 --max-time 30 \
  --header 'Accept: application/json' \
  --output "$tmp/registry.json" \
  'https://registry.npmjs.org/@kelcode%2ftooley'
jq -e --arg package "$package" '.name == $package and (.versions | type == "object")' \
  "$tmp/registry.json" > /dev/null

while IFS= read -r tag; do
  [[ "$tag" =~ ^js/v([0-9]+\.[0-9]+\.[0-9]+)$ ]] || continue
  version="${BASH_REMATCH[1]}"
  [[ -z "$requested_version" || "$version" == "$requested_version" ]] || continue
  if grep -Fxq -- "$tag" "$tmp/releases"; then
    echo "$tag: GitHub release already exists; leaving it unchanged."
    continue
  fi

  if ! jq -e --arg version "$version" '.versions | has($version)' "$tmp/registry.json" > /dev/null; then
    echo "$tag: not publicly available on npm; no GitHub release created."
    if [[ -n "$requested_version" ]]; then
      exit 1
    fi
    continue
  fi

  # Require the expected published package identity and distribution metadata.
  jq -e --arg version "$version" --arg package "$package" --arg repo "$repo" '
    .versions[$version] |
    .name == $package and .version == $version and
    ((.repository.url // "") | ascii_downcase) ==
      (("git+https://github.com/" + $repo + ".git") | ascii_downcase) and
    ((.dist.shasum // "") | test("^[a-f0-9]{40}$")) and
    ((.dist.integrity // "") | startswith("sha512-")) and
    .dist.tarball == ("https://registry.npmjs.org/@kelcode/tooley/-/tooley-" + $version + ".tgz")
  ' "$tmp/registry.json" > /dev/null

  ref="refs/tags/$tag"
  [[ "$(git cat-file -t "$ref")" == tag ]] || {
    echo "$tag: expected an annotated release tag." >&2
    exit 1
  }
  git merge-base --is-ancestor "$ref^{commit}" HEAD
  git show "$ref:packages/js/package.json" > "$tmp/package.json"
  jq -e --arg version "$version" --arg package "$package" \
    '.name == $package and .version == $version' "$tmp/package.json" > /dev/null
  runtime="$(jq -er '.engines.node | strings | select(length > 0)' "$tmp/package.json")"
  contract="$(git show "$ref:contracts/openapi.json" | jq -er '.info.version | strings | select(length > 0)')"

  # Extract the exact version section from the tagged changelog.
  git show "$ref:packages/js/CHANGELOG.md" > "$tmp/changelog.md"
  awk -v version="$version" '
    $1 == "##" {
      if (found) exit
      if ($2 == version) found = 1
      next
    }
    found { print }
    END { if (!found) exit 1 }
  ' "$tmp/changelog.md" > "$tmp/changes.md"
  grep -q '[^[:space:]]' "$tmp/changes.md"
  if [[ "$version" == 0.1.0 ]]; then
    # The original tarball said release candidate; publication is now verified.
    sed -i 's/Initial release candidate/Initial public release/' "$tmp/changes.md"
  fi

  {
    printf '## Changes\n\n'
    cat "$tmp/changes.md"
    printf '\n## Installation\n\n'
    printf '%s\n' '~~~sh' "npm install $package@$version" '~~~'
    printf '\n- [Published npm package](https://www.npmjs.com/package/%s/v/%s)\n' "$package" "$version"
    printf -- '- Node.js: %s\n- Tooley commercial API contract: %s\n' "$runtime" "$contract"
    printf -- '- npm tarball SHA-1: %s\n' "$(jq -r --arg version "$version" '.versions[$version].dist.shasum' "$tmp/registry.json")"
  } > "$tmp/notes.md"

  # Do not assign a repository-wide latest release to one SDK in a monorepo.
  gh release create "$tag" --repo "$repo" --verify-tag --latest=false \
    --title "JavaScript SDK v$version" --notes-file "$tmp/notes.md"
done < "$tmp/tags"
