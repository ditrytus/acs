#!/bin/sh
# Action of the move that the merge-behind trigger fires: the base of a PR that
# the human asked to merge has moved, so it updates the branch again. After
# three updates it stops and puts the question to the human, so that a PR whose
# base keeps moving is not updated without end.
#
# An update counts before it runs, so that one that fails also counts.
set -u
. "$(dirname "$0")/../lib/pr-merge.sh"

limit=3
count=$(updates)
# The label is of another PR: nobody asked to merge this one.
[ -n "$count" ] || exit 0
case "$count" in
  *[!0-9]*) count=$limit ;;
esac

if [ "$count" -ge "$limit" ]; then
  acs assume "$ACS_TASK" "The board updated the branch of $pr $limit times, and main moved again before the PR merged.

Default taken: no more updates. To try again, press \`merge\` on the board (three more updates), or merge on GitHub." >/dev/null || fail "cannot record the question on $ACS_TASK"
  acs edit "$ACS_TASK" --unlabel merge-updates >/dev/null || fail "cannot unlabel $ACS_TASK"
  exit 0
fi

set_updates "$((count + 1))"
update_branch
