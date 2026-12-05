#!/bin/sh
# Shared by the merge actions and the merge-behind probe. It reads the task's
# "pr" link into pr, its number into number and the owner/name of its
# repository into slug.
. "$(dirname "$0")/../lib/gh-out.sh"

pr="${ACS_LINK_PR:-}"
slug=$(printf '%s' "$pr" | sed -n 's|^https://[^/]*/\([^/]*/[^/]*\)/pull/[0-9].*|\1|p')
number=$(printf '%s' "$pr" | sed -n 's|.*/pull/\([0-9]*\).*|\1|p')

# The label merge-updates is "NUMBER:COUNT". It names the PR, so that the
# label that a merged PR leaves on a task means nothing for the next PR.

# updates prints the count of the label for this PR, and nothing when the task
# has no label for it.
updates() {
  case "${ACS_LABEL_MERGE_UPDATES:-}" in
    "$number":*) printf '%s' "${ACS_LABEL_MERGE_UPDATES#*:}" ;;
  esac
}

# set_updates labels the task. acs refuses an edit that changes nothing, so it
# asks for none.
set_updates() {
  [ "${ACS_LABEL_MERGE_UPDATES:-}" = "$number:$1" ] ||
    acs edit "$ACS_TASK" --label "merge-updates=$number:$1" >/dev/null ||
    fail "cannot label $ACS_TASK"
}

fail() {
  echo "$*" >&2
  exit 1
}

# gh_or_fail runs gh and leaves its output in out. When gh fails, the script
# ends with the reason.
gh_or_fail() {
  out=$(gh_out "$@") || fail "$out"
}

# readable reports whether out is one JSON value that the jq condition accepts.
# A script asks before it decides on a field, so that an answer that it cannot
# read does not pass for a "no".
readable() {
  printf '%s' "$out" | jq -es "length == 1 and (.[0] | $1)" >/dev/null 2>&1
}

known_state='.state == "OPEN" or .state == "MERGED" or .state == "CLOSED"'

# require ends the script unless out is readable.
require() {
  readable "$1" || fail "gh gave an answer that cannot be read: $out"
}

# field prints one field of the JSON in out.
field() {
  printf '%s' "$out" | jq -r "$1"
}

# update_branch brings the branch of the PR up to date with its base, by rebase
# when the repository allows it, else by a merge.
update_branch() {
  gh_or_fail repo view "$slug" --json rebaseMergeAllowed
  require '.rebaseMergeAllowed | type == "boolean"'
  if [ "$(field .rebaseMergeAllowed)" = "true" ]; then
    gh_or_fail pr update-branch "$pr" --rebase
  else
    gh_or_fail pr update-branch "$pr"
  fi
}
