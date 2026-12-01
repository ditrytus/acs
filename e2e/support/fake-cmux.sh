#!/bin/sh
# The fake cmux of the suite for the Go tests; see fake-cmux.mjs. They run it
# with CMUX_FAKE_STATE and CMUX_FAKE_LOG set.
exec node "$(dirname "$0")/fake-cmux.mjs" "$@"
