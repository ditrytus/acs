#!/bin/sh
# Each run adds a line to probed-TASK. delay-TASK holds the seconds that the
# probe takes, and the probe does not end while hold-TASK exists.
echo >>"$ACS_BOARD/probed-$ACS_TASK"
if [ -f "$ACS_BOARD/delay-$ACS_TASK" ]; then sleep "$(cat "$ACS_BOARD/delay-$ACS_TASK")"; fi
while [ -f "$ACS_BOARD/hold-$ACS_TASK" ]; do sleep 0.05; done
test -e "$ACS_BOARD/conflict-$ACS_TASK"
