#!/bin/sh
# Check for the manual move from review to accepted (see ../profile.yaml).
# Refuses only while the task's "pr" link (ACS_LINK_PR) names a pull
# request that GitHub still reports as open: the pr-merged trigger, not
# this check, is what should move the task once it is merged.
#
# Exit 0: the task has no pr link, or GitHub reports the pull request as
#   merged.
# Exit 1: GitHub reports the pull request as open. Prints what to do.
# Exit 2: an error, such as gh failing to reach GitHub. Prints the error.
set -u
gh_out_lib="$(dirname "$0")/../lib/gh-out.sh"
[ -r "$gh_out_lib" ] || { echo "missing $gh_out_lib" >&2; exit 2; }
. "$gh_out_lib"

pr="${ACS_LINK_PR:-}"
if [ -z "$pr" ]; then
    exit 0
fi

json=$(gh_out pr view "$pr" --json state)
if [ $? -ne 0 ]; then
    echo "$json" >&2
    exit 2
fi

state=$(printf '%s' "$json" | jq -r '.state' 2>/dev/null)
if [ "$state" = "OPEN" ]; then
    echo "PR $pr is open. Merge it on GitHub; the board follows within a minute. To send the task back, submit a review with comments."
    exit 1
fi

exit 0
