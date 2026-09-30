# acs: the Agent Coordination System

`acs` coordinates standalone agent sessions and humans that work on one project.

- A **profile** gives the workflow: the statuses, the transitions, and who can do each transition.
- An **event log**, `BOARD.log`, records each change. The log is the only source of truth.
- `acs` renders the log into `BOARD.md`, a board that a human can read quickly.
- `acs` keeps checkpoints of the log in a git ref, so that the log has a backup and can move to a different machine.

ACS uses `acs` to coordinate its own development; this repository's own board lives outside it, in the owner's private wiki.

`acs dashboard` opens the picture: the project's workflows as layered graphs, every task a chip in its status, live. Select a chip to show its task tab beside the Needs-you tab, with its move buttons and the full detail of a task, and see everything that needs you in one column. A count on the tab, and a notification, call your attention to it; a panel at the bottom carries the full event stream.

![The dashboard's picture: two workflows, each a layered graph of status boxes with task chips inside them, a shelf of frozen statuses below the path, and collapsed done/dropped counts.](docs/img/dashboard-picture-light-1600.png)

## The manual

[docs/](docs/README.md) is the full user manual: install, start a project, every profile field, every command, agents and hooks, running a project day to day, durability, and troubleshooting.

## Install

```sh
make install     # installs acs into $GOBIN
make check       # formats, vets and tests
```

## Start

```sh
acs -C path/to/project init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
acs start coordinator
acs create --title "Write the parser" --type feature
acs show DEMO-1
acs move DEMO-1 in-progress
acs checkpoint
```

`acs init` writes a project profile that extends the one it names, and
`acs start` runs the coordinator from it: from nothing to a running
coordinator, in two commands. See
[docs/start-a-project.md](docs/start-a-project.md) for that walkthrough
in full, and [docs/getting-started.md](docs/getting-started.md) for the
rest, with real output copied from each command.

## Contributing

See `AGENTS.md` for this repository's own conventions: its checks, its skills, and its design and comment rules.
