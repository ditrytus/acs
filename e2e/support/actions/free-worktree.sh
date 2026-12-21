#!/bin/sh
# Each run adds a line to action-ran-TASK. The action fails with the text of
# action-fails-TASK while that file exists, and passes while it does not.
echo >>"$ACS_BOARD/action-ran-$ACS_TASK"
if [ -f "$ACS_BOARD/action-fails-$ACS_TASK" ]; then
  cat "$ACS_BOARD/action-fails-$ACS_TASK"
  exit 1
fi
