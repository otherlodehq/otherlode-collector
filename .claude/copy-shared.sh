#!/bin/sh
set -eu
src=${1:?usage: copy-shared.sh <path to an otherlode-agent checkout>}
here=$(cd "$(dirname "$0")" && pwd)
src=$(cd "$src" && git rev-parse --show-toplevel)
top=$(git rev-parse --show-toplevel)
if [ "$src" = "$top" ]; then
  echo "copy-shared: run this in the repo to copy into, not in otherlode-agent." >&2
  exit 1
fi
cd "$top"
paths=$(grep -v -e '^#' -e '^$' "$src/.claude/shared-files")
# shellcheck disable=SC2086
for repo in "$src" "$top"; do
  if [ -n "$(git -C "$repo" status --porcelain --ignored --untracked-files=all -- $paths)" ]; then
    echo "copy-shared: $repo has a file in a shared path that is changed, untracked or ignored." >&2
    exit 1
  fi
done
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# shellcheck disable=SC2086
git -C "$src" archive -o "$tmp/shared.tar" HEAD -- $paths
# shellcheck disable=SC2086
rm -rf -- $paths
tar -xf "$tmp/shared.tar"
sh "$here/check-shared.sh" "$src"
echo "Copied from otherlode-agent $(git -C "$src" log -1 --format='%h on %D')."
# shellcheck disable=SC2086
git status --short -- $paths
