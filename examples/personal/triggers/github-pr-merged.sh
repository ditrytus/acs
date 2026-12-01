#!/bin/sh
# Probe for the pr-merged trigger (see ../profile.yaml). Reads the task's
# "pr" link (ACS_LINK_PR) and asks GitHub, through the gh CLI, whether that
# pull request is merged.
#
# Exit 0: merged, and the default branch of the repository contains the
#   merge commit. The first line of stdout, the merge commit, is the
#   evidence that the move records.
# Exit 1: not merged (yet), or the task has no pr link.
# Exit 2: an error, such as gh failing to reach GitHub, or a merge that the
#   default branch does not contain (a stacked PR that merged onto a branch
#   that is not in main). acs poll reports
#   this on stderr and tries again at the next pass; it moves nothing.
set -u
gh_out_lib="$(dirname "$0")/../lib/gh-out.sh"
[ -r "$gh_out_lib" ] || { echo "missing $gh_out_lib" >&2; exit 2; }
. "$gh_out_lib"

pr="${ACS_LINK_PR:-}"
if [ -z "$pr" ]; then
    exit 1
fi

json=$(gh_out pr view "$pr" --json state,mergeCommit,baseRefName,url)
if [ $? -ne 0 ]; then
    echo "$json" >&2
    exit 2
fi

state=$(printf '%s' "$json" | jq -r '.state' 2>/dev/null)
if [ "$state" != "MERGED" ]; then
    exit 1
fi

commit=$(printf '%s' "$json" | jq -r '.mergeCommit.oid' 2>/dev/null)
if [ -z "$commit" ] || [ "$commit" = "null" ]; then
    echo "gh reported the pull request as merged, but with no merge commit" >&2
    exit 2
fi

base=$(printf '%s' "$json" | jq -r '.baseRefName' 2>/dev/null)
url=$(printf '%s' "$json" | jq -r '.url' 2>/dev/null)
repo=$(printf '%s' "$url" | sed -n 's|^https://[^/]*/\([^/]*/[^/]*\)/pull/.*|\1|p')
if [ -z "$repo" ]; then
    echo "cannot read the repository from the pull request URL: $url" >&2
    exit 2
fi

default=$(gh_out repo view "$repo" --json defaultBranchRef --jq .defaultBranchRef.name)
if [ $? -ne 0 ] || [ -z "$default" ]; then
    echo "$default" >&2
    exit 2
fi

status=$(gh_out api "repos/$repo/compare/$default...$commit" --jq .status)
if [ $? -ne 0 ]; then
    echo "$status" >&2
    exit 2
fi
case "$status" in
identical | behind) ;;
*)
    echo "PR $pr merged onto $base, and the merge commit $commit is not in $default" >&2
    exit 2
    ;;
esac

printf '%s\n' "$commit"
exit 0
