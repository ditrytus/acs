#!/bin/sh
# Probe for the review-submitted trigger (see ../profile.yaml). Reads the
# task's "pr" link (ACS_LINK_PR) and asks GitHub, through the gh CLI,
# whether a review or a top-level comment landed after ACS_STATUS_SINCE
# while the pull request is still open. GitHub wraps a single inline
# comment inside a submitted review, so this covers both.
#
# Exit 0: yes. The first line of stdout, the pull request's URL, is the
#   evidence that the move records.
# Exit 1: not yet, the pull request is closed, or the task has no pr link.
# Exit 2: an error, such as gh failing to reach GitHub. acs poll reports
#   this on stderr and tries again at the next pass; it moves nothing.
set -u
gh_out_lib="$(dirname "$0")/../lib/gh-out.sh"
[ -r "$gh_out_lib" ] || { echo "missing $gh_out_lib" >&2; exit 2; }
. "$gh_out_lib"

pr="${ACS_LINK_PR:-}"
if [ -z "$pr" ]; then
    exit 1
fi
since="${ACS_STATUS_SINCE:-}"

json=$(gh_out pr view "$pr" --json state,url,reviews,comments)
if [ $? -ne 0 ]; then
    echo "$json" >&2
    exit 2
fi

state=$(printf '%s' "$json" | jq -r '.state' 2>/dev/null)
if [ "$state" != "OPEN" ]; then
    exit 1
fi

after=$(printf '%s' "$json" | jq -r --arg since "$since" '
    [.reviews[]?.submittedAt, .comments[]?.createdAt] | map(select(. > $since)) | length
' 2>/dev/null)
if [ -z "$after" ] || [ "$after" = "0" ]; then
    exit 1
fi

printf '%s\n' "$(printf '%s' "$json" | jq -r '.url')"
exit 0
