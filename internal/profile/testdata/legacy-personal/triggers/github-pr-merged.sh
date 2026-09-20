#!/bin/sh
# Probe for the pr-merged trigger (see ../profile.yaml). Reads the task's
# "pr" link (ACS_LINK_PR) and asks GitHub, through the gh CLI, whether that
# pull request is merged.
#
# Exit 0: merged. The first line of stdout, the merge commit, is the
#   evidence that the move records.
# Exit 1: not merged (yet), or the task has no pr link.
# Exit 2: an error, such as gh failing to reach GitHub. acs poll reports
#   this on stderr and tries again at the next pass; it moves nothing.
set -u

pr="${ACS_LINK_PR:-}"
if [ -z "$pr" ]; then
    exit 1
fi

json=$(gh pr view "$pr" --json state,mergeCommit 2>&1)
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

printf '%s\n' "$commit"
exit 0
