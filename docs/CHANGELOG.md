# Changelog

Each entry is one task's own release, in the format every task after this
one uses: a heading, `## VERSION (DATE) — TASK: title`, and under it a
line naming what a project must change to keep working with it, `Adopt:
...`, or `Adopt: nothing` when it asks a project for nothing at all. `acs`
names the version a project last adopted (`acs adopt`) when it differs
from the version running now; read from that version down to find what
changed.

## PLACEHOLDER_VERSION (2026-09-27) — ACS-113: the binary carries a version, and a project adopts it

The binary now carries a version, set at build time from `git describe
--tags --always --dirty`. `acs init` records it as the version a project
adopted; `acs adopt [VERSION]` records a later one, by any actor, default
the running binary's own. The first `acs` command of an agent's session
prints one line to standard error, once, when the running binary's
version differs from the version this project adopted; `acs check` warns
the same way every time. This file is new, and holds this entry and
every later one.

Adopt: nothing
