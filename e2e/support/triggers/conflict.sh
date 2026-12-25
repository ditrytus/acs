#!/bin/sh
# Each run adds a line to probed-TASK. delay-TASK holds the seconds that the
# probe takes, and the probe does not end while hold-TASK exists. A probe with
# a delay adds its process group to stoppable-groups.
echo >>"$ACS_BOARD/probed-$ACS_TASK"
if [ -f "$ACS_BOARD/delay-$ACS_TASK" ]; then
  ps -o pgid= -p $$ >>"$ACS_BOARD/stoppable-groups"
  sleep "$(cat "$ACS_BOARD/delay-$ACS_TASK")"
fi
while [ -f "$ACS_BOARD/hold-$ACS_TASK" ]; do sleep 0.05; done
# While probe-fails-TASK exists, the probe fails: exit 1 only says no.
[ ! -f "$ACS_BOARD/probe-fails-$ACS_TASK" ] || exit 3
test -e "$ACS_BOARD/conflict-$ACS_TASK"
