#!/bin/sh
# Action of each move that takes a task away from the human without a merge:
# it turns off the auto-merge of the PR, so that GitHub does not merge work
# that is pushed after the move and that the human has not seen.
#
# It asks GitHub and not the label, so that it also stops an auto-merge that
# was turned on by hand. When it cannot, the move is refused.
set -u
. "$(dirname "$0")/../lib/pr-merge.sh"

if [ -n "$pr" ]; then
  gh_or_fail pr view "$pr" --json state,autoMergeRequest
  require "($known_state) and has(\"autoMergeRequest\")"
  if [ "$(field .state)" = "OPEN" ] && [ "$(field '.autoMergeRequest != null')" = "true" ]; then
    gh_or_fail pr merge "$pr" --disable-auto
  fi
fi
if [ -n "${ACS_LABEL_MERGE_UPDATES:-}" ]; then
  acs edit "$ACS_TASK" --unlabel merge-updates >/dev/null || fail "cannot unlabel $ACS_TASK"
fi
