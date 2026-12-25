#!/bin/sh
set -eu
[ $# -gt 0 ] || set -- "$(git rev-parse --show-toplevel)"
failed=0
echo "| Repo | Default branch on origin | Checked out | Behind it | Commits on no remote branch | Files changed | Stashes | Commit hook |"
echo "| --- | --- | --- | --- | --- | --- | --- | --- |"
for dir in "$@"; do
  if ! top=$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null); then
    echo "repo-state: $dir is not in a git repo." >&2
    failed=1
    continue
  fi
  name=$(basename "$top")
  default=$(git -C "$top" ls-remote --symref origin HEAD | sed -n 's,^ref: refs/heads/\(.*\)	HEAD$,\1,p') || default=
  if [ -z "$default" ] || ! git -C "$top" fetch -q --prune origin '+refs/heads/*:refs/remotes/origin/*'; then
    echo "repo-state: cannot read origin for $name." >&2
    failed=1
    continue
  fi
  if ! git -C "$top" rev-parse --verify --quiet HEAD >/dev/null; then
    echo "repo-state: $name has no commit checked out." >&2
    failed=1
    continue
  fi
  head=$(git -C "$top" symbolic-ref --short -q HEAD) || head="detached at $(git -C "$top" rev-parse --short HEAD)"
  behind=$(git -C "$top" rev-list --count "HEAD..origin/$default")
  local_only=
  for branch in $(git -C "$top" for-each-ref --format='%(refname:lstrip=2)' refs/heads); do
    count=$(git -C "$top" rev-list --count "refs/heads/$branch" --not --remotes=origin)
    [ "$count" -eq 0 ] || local_only="$local_only${local_only:+, }$count on $branch"
  done
  for commit in $(git -C "$top" worktree list --porcelain | awk '/^HEAD /{h=$2} /^detached$/{print h}'); do
    count=$(git -C "$top" rev-list --count "$commit" --not --remotes=origin)
    [ "$count" -eq 0 ] || local_only="$local_only${local_only:+, }$count detached"
  done
  changed=$(git -C "$top" status --porcelain --untracked-files=all | wc -l | tr -d ' ')
  stashes=$(git -C "$top" stash list | wc -l | tr -d ' ')
  hook=off
  [ "$(git -C "$top" config core.hooksPath || true)" != .githooks ] || hook=on
  echo "| $name | $default $(git -C "$top" rev-parse --short "origin/$default") | $head | $behind | ${local_only:-none} | $changed | $stashes | $hook |"
done
exit $failed
