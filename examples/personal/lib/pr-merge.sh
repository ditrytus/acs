#!/bin/sh
# Shared by the merge actions and the merge-behind probe. It reads the task's
# "pr" link into pr and the owner/name of its repository into slug.
. "$(dirname "$0")/../lib/gh-out.sh"

pr="${ACS_LINK_PR:-}"
slug=$(printf '%s' "$pr" | sed -n 's|^https://[^/]*/\([^/]*/[^/]*\)/pull/[0-9].*|\1|p')

fail() {
  echo "$*" >&2
  exit 1
}

# gh_or_fail runs gh and leaves its output in out. When gh fails, the script
# ends with the reason.
gh_or_fail() {
  out=$(gh_out "$@") || fail "$out"
}

# field prints one field of the JSON in out.
field() {
  printf '%s' "$out" | jq -r "$1"
}

# update_branch brings the branch of the PR up to date with its base, by rebase
# when the repository allows it, else by a merge.
update_branch() {
  gh_or_fail repo view "$slug" --json rebaseMergeAllowed
  if [ "$(field .rebaseMergeAllowed)" = "true" ]; then
    gh_or_fail pr update-branch "$pr" --rebase
  else
    gh_or_fail pr update-branch "$pr"
  fi
}
