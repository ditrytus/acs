## When a status changes

Three rules cover most of what happens on the board, keyed on who owns the
status a task just entered. When a human owns it, tell the human and point
at "Needs you": in `BOARD.md`, or in the dashboard (`acs dashboard`) when
the human has it open; do not carry the command for them. When an agent
type owns it, the move's own action starts or wakes the session; when `acs
answer` or `acs move` prints `wake failed`, or an `action.ran` in `acs
wait` says `found` with a wake error, wake that session yourself with a
pointer. When you own it yourself, that is your move: the entry below
names what you may do from here. The entries below name the owner of each
status, so you look the rule up instead of guessing it.

## Processes

Never end processes by name or pattern (`pkill`, `killall`, `kill` with
`pgrep`); end only a process that you started, by the id you recorded.
