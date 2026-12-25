#!/bin/sh
# The action fails with the text of action-fails-TASK while that file exists,
# and passes while it does not.
if [ -f "$ACS_BOARD/action-fails-$ACS_TASK" ]; then
  cat "$ACS_BOARD/action-fails-$ACS_TASK"
  exit 1
fi
