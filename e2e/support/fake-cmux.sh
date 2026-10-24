#!/bin/sh
# The fake cmux of the suite; see fake-cmux.mjs. A script named "cmux" on PATH
# runs it, with CMUX_FAKE_STATE and CMUX_FAKE_LOG set.
exec node "$(dirname "$0")/fake-cmux.mjs" "$@"
