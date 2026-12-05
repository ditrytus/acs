#!/bin/sh
# Action of the merge move: it updates the branch of the task's PR from its
# base and turns on auto-merge with the repository's merge method. The label
# merge-updates counts the updates and marks the task as one to merge.
#
# It refuses, and changes nothing, when the task has no PR, when the PR is not
# open or has a conflict, and when its base is not the default branch: a merge
# there would not wait for the checks that protect the default branch.
set -u
. "$(dirname "$0")/../lib/pr-merge.sh"

[ -n "$pr" ] || fail "$ACS_TASK has no pr link: there is no PR to merge"
[ -n "$slug" ] || fail "the pr link is not a pull request URL: $pr"

gh_or_fail pr view "$pr" --json state,mergeable,isDraft,baseRefName
require "($known_state) and (.mergeable | type == \"string\") and (.isDraft | type == \"boolean\") and (.baseRefName | type == \"string\")"
state=$(field .state)
base=$(field .baseRefName)
draft=$(field .isDraft)
[ "$state" = "OPEN" ] || fail "the PR is $state, not open: $pr"
[ "$(field .mergeable)" != "CONFLICTING" ] || fail "the PR has a conflict with $base: $pr"

gh_or_fail repo view "$slug" --json defaultBranchRef,viewerDefaultMergeMethod
require '(.defaultBranchRef.name | type == "string") and (.viewerDefaultMergeMethod | type == "string")'
default=$(field .defaultBranchRef.name)
[ "$base" = "$default" ] || fail "the PR targets $base, not $default: merge the PR under it first: $pr"
case "$(field .viewerDefaultMergeMethod)" in
  SQUASH) method=--squash ;;
  REBASE) method=--rebase ;;
  *) method=--merge ;;
esac

# Where the repository allows no auto-merge, nothing is changed: a draft that
# was ready for a moment would still count as a request for review.
gh_or_fail api "repos/$slug" --jq .allow_auto_merge
[ "$out" != "false" ] || fail "the repository $slug allows no auto-merge: merge the PR on GitHub: $pr"

update_branch
# A draft cannot have auto-merge. It is marked ready late, so that a failed
# update leaves it a draft.
if [ "$draft" = "true" ]; then
  gh_or_fail pr ready "$pr"
fi
set_updates 1
if ! out=$(gh_out pr merge "$pr" --auto "$method"); then
  reason=$out
  acs edit "$ACS_TASK" --unlabel merge-updates >/dev/null
  [ "$draft" != "true" ] || gh_or_fail pr ready "$pr" --undo
  fail "the branch is updated, and auto-merge is not on: $reason"
fi
