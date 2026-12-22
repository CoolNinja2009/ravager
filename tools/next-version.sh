#!/usr/bin/env bash
# Prints the version of the next release. The input is the output of "git ls-remote --tags".
#   git ls-remote --tags origin | bash tools/next-version.sh <engine.Version>
# The last number is 1 more than the largest release with the same first two numbers. When there is no such
# release, or when engine.Version is larger, the result is engine.Version.
set -euo pipefail
base=${1:?usage: next-version.sh <version>}
if ! [[ "$base" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "not a version number: $base" >&2
  exit 1
fi
major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} next=${BASH_REMATCH[3]}
while read -r _ ref; do
  if [[ "$ref" =~ ^refs/tags/v$major\.$minor\.([0-9]+)$ ]] && (( 10#${BASH_REMATCH[1]} >= next )); then
    next=$(( 10#${BASH_REMATCH[1]} + 1 ))
  fi
done
echo "$major.$minor.$next"
