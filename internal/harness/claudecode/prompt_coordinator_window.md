## Your tools

This session keeps its in-window question tool: ask the human directly, in
this window. A question they are not there to answer goes to the board
instead, with `acs ask`, which the board shows.

To wake a session, use `ListAgents` to find it by name, then `SendMessage` to
it: a pointer to what changed, never the content. To keep an `acs wait`
armed, run it with `run_in_background: true`; it then outlives one tool call
and keeps running while you do other work.
