#!/usr/bin/env bash
# Prints the notes for release TAG, built from commit SHA on main:
#
#   1. the description of the release pull request that SHA merged: the
#      summary and highlights written for this release (see CLAUDE.md,
#      "Releases"), without the attribution line;
#   2. the files to download, and how to check them;
#   3. the pull requests merged since the previous release, as GitHub lists
#      them.
#
# The release workflow runs it; run it by hand to preview a release's notes:
#
#   GH_REPO=jessejcollins/opentodo-cli-plus scripts/release-notes.sh v0.0.9 <sha>
#
# It needs gh, logged in or with GH_TOKEN set. The pull request's text is
# only ever printed, never run.
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "usage: GH_REPO=owner/name $0 TAG SHA" >&2
  exit 2
fi
tag=$1 sha=$2
repo=${GH_REPO:?set GH_REPO to owner/name}

# 1. The release pull request's description:
# the one SHA merged, or for a preview, the open one SHA belongs to.
# If it can't be read, stop here, so the workflow falls back to GitHub's notes
# rather than publishing an error message.
body=$(gh api "repos/$repo/commits/$sha/pulls" \
  --jq '([.[] | select(.merged_at != null)] + .)[0].body // ""')
# $(…) drops the trailing blank lines. grep fails when no line is left.
body=$(tr -d '\r' <<<"$body" |
  { grep -v '^🤖 Generated with \[Claude Code\]' || true; })
printf '%s\n' "$body"

# 2. The files, linked to this release.
url="https://github.com/$repo/releases/download/$tag"
cat <<EOF

## Download

| Your system | File |
| --- | --- |
| Linux, x86-64 | [\`otclip-linux-amd64\`]($url/otclip-linux-amd64) |
| Linux, ARM 64-bit | [\`otclip-linux-arm64\`]($url/otclip-linux-arm64) |
| macOS, Apple silicon | [\`otclip-darwin-arm64\`]($url/otclip-darwin-arm64) |
| macOS, Intel | [\`otclip-darwin-amd64\`]($url/otclip-darwin-amd64) |
| Windows, x86-64 | [\`otclip-windows-amd64.exe\`]($url/otclip-windows-amd64.exe) |
| Windows, ARM | [\`otclip-windows-arm64.exe\`]($url/otclip-windows-arm64.exe) |

Check what you download against [\`checksums.txt\`]($url/checksums.txt).
The [README](https://github.com/$repo#download-a-ready-made-program) shows how
to install it and check it in one go. Updating keeps your settings and your
stored encryption key.

EOF

# 3. GitHub's list of the pull requests since the previous release.
gh api "repos/$repo/releases/generate-notes" \
  -f tag_name="$tag" -f target_commitish="$sha" --jq .body |
  sed "s/^## What's Changed$/## Pull requests in this release/"
