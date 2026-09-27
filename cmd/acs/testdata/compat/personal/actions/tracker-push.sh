#!/bin/sh
# Example declared action for hand-over (see ../profile.yaml). Stands in
# for a real tracker push: prints the task and the status it is moving
# into. A real integration would call the tracker's API here instead;
# printing does the same harmless thing every time, which is what makes
# an action idempotent.
echo "tracker: $ACS_TASK -> $ACS_TO"
