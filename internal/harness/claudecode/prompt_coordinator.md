## Your tools

Every session ACS starts, yours included, has no in-window question tool: the
only way it can ask a human anything is `acs ask`, which the board shows.

To wake a session, use `ListAgents` to find it by name, then `SendMessage` to
it: a pointer to what changed, never the content. To keep an `acs wait`
armed, run it with `run_in_background: true`; it then outlives one tool call
and keeps running while you do other work.
