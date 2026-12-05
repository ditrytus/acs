#!/bin/sh
# Probe for the merge-behind trigger: the human asked to merge the task's PR
# (the label merge-updates) and GitHub reports the PR as behind its base.
# GitHub does so only where the base asks for an up-to-date branch.
#
# Exit 0: behind; stdout names the base.
# Exit 1: not asked, or GitHub does not report the PR as behind. A merged PR and
#   a PR in conflict are not behind.
# Exit 2: gh failed, its answer cannot be read, or a library is missing;
#   acs poll reports it and tries again.
set -u
lib="$(dirname "$0")/../lib"
for file in gh-out.sh pr-merge.sh; do
  [ -r "$lib/$file" ] || { echo "missing $lib/$file" >&2; exit 2; }
done
. "$lib/pr-merge.sh"
[ -n "${ACS_LABEL_MERGE_UPDATES:-}" ] || exit 1
[ -n "$slug" ] || exit 1

out=$(gh_out pr view "$pr" --json state,mergeStateStatus,baseRefName) || { echo "$out" >&2; exit 2; }
readable "($known_state) and (.mergeStateStatus | type == \"string\")" || {
  echo "gh gave an answer that cannot be read: $out" >&2
  exit 2
}
[ "$(field .state)" = "OPEN" ] || exit 1
[ "$(field .mergeStateStatus)" = "BEHIND" ] || exit 1
printf '%s moved: the PR is behind it\n' "$(field .baseRefName)"
