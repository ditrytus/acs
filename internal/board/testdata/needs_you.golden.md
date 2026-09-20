## Needs you

Commands run in `<root>`, or with `ACS_BOARD=<root>`.

### T-1 Write the doc
`proposed` since 2026-09-18 12:00Z

Read the header. Accept the proposal, or send it back with a note that says what to change.

> New summary that explains the proposal.

- proposed-to-new: `acs move T-1 new`

### T-2 Fix the login bug
`review` since 2026-09-18 12:00Z

Review the PR and merge it. Then accept the task, or send it back with a note.

> PR https://example.com/acs/pull/1

- review-to-done: `acs move T-2 done`
- review-to-in-progress: `acs move T-2 in-progress --note "..."`

### T-3 Investigate the flaky test
`blocked` since 2026-09-18 12:00Z

> the CI account needs a token

- blocked-to-new: `acs move T-3 new --note "..."`

### Questions

- **T-4** Use library A or library B? — asked by coordinator — `acs answer T-4 "..."`

### Assumptions

- **T-2** assuming the fix needs no migration, because the schema is unchanged — assumed by developer — `acs ack T-2 16`
- **T-6** assuming the rollout needs no profile change, because none is named — assumed by developer — `acs ack T-6 26`

