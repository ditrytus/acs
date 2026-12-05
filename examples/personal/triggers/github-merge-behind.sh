#!/bin/sh
# Probe for the merge-behind trigger: the human asked to merge the task's PR
# (the label merge-updates) and the PR is behind its base.
#
# Exit 0: behind; stdout names the base and the count of commits.
# Exit 1: not asked, not open, up to date, or in conflict (the conflict has its
#   own trigger).
# Exit 2: gh failed; acs poll reports it and tries again.
set -u
[ -n "${ACS_LABEL_MERGE_UPDATES:-}" ] || exit 1
lib="$(dirname "$0")/../lib/pr-merge.sh"
[ -r "$lib" ] || { echo "missing $lib" >&2; exit 2; }
. "$lib"
[ -n "$slug" ] || exit 1

out=$(gh_out pr view "$pr" --json state,mergeable,baseRefName,headRefName) || { echo "$out" >&2; exit 2; }
[ "$(field .state)" = "OPEN" ] || exit 1
[ "$(field .mergeable)" != "CONFLICTING" ] || exit 1
base=$(field .baseRefName)
head=$(field .headRefName)
behind=$(gh_out api "repos/$slug/compare/$base...$head" --jq .behind_by) || { echo "$behind" >&2; exit 2; }
[ "${behind:-0}" != "0" ] || exit 1
printf '%s moved: %s commit(s) behind\n' "$base" "$behind"
