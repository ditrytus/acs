# acs: conventions for agents

This repository is `acs`, the CLI of the Agent Coordination System. Read `README.md` first. The design records are in the personal wiki of the owner, in the folder `acs/`: read `overview.md`, `acs-cli.md` and the decisions in `acs/decisions/`.

## Checks

- CI runs the whole check on every push to a pull request and to `main`, while the repository is public (`docs/ci.md`).
- The project that uses this repository says what a developer runs before a hand-over.
- `make check` is the whole check. It formats the code, vets it, lints it with golangci-lint, and runs the tests once with no `CLAUDECODE` set and once with it set.
- One heavy target runs at a time on a machine: `check`, `test`, `test-unit`, `test-e2e` and `test-claude-code` wait for their turn in a queue (`scripts/checkqueue`). A command that waits says how many are ahead. Let it wait: do not stop it, do not start a second one, and do not examine the load of the machine first. The wait can be longer than the time limit of your shell tool, so run such a command, and an `acs move` that runs one, in the background. `make check-queue` shows the queue.
- Run `make hooks` once in each clone. The pre-push hook then runs `make fmt vet lint` on every push, in every worktree of the clone, and refuses the push when one of them fails or `fmt` changes a file. It runs no test, so a push does not wait in the queue. Never push with `--no-verify`.
- A test sets its own actor with `t.Setenv`; a package's `TestMain` clears the shell's, so no test's outcome depends on the shell it runs in.
- For a change to locks, the log or checkpoints, also run `go test -race -count=1 ./...`. Run it with the toolchain of `go.mod`: Go 1.26.0 to 1.26.4 make this run fail by chance on macOS arm64.
- Each fix and each feature has a test. If you revert the change, the test must show a failure. Show this: revert the change, run the test, see the failure, then restore the change. Write the result in the PR.

## End-to-end tests

- The scenarios are Gherkin `.feature` files in `e2e/features/`. Playwright with playwright-bdd runs them. TypeScript steps are in `e2e/steps/`, and the world, the page objects and the profile of the fixture project are in `e2e/support/`.
- `make test-e2e` runs the suite, and `make test` runs the unit tests and the suite. The first run in a clone or a worktree does the setup itself (`npm ci` and `npx playwright install chromium`); it runs again when `e2e/package-lock.json` changes. `make e2e-setup` runs the setup by hand.
- A step speaks the language of the board: "the human moves "x" to new on the dashboard". A `.feature` file has no CSS selector, no flag and no file path. Selectors are in the page objects, and commands are in the steps.
- Each scenario has its own fixture project and, if it needs one, its own dashboard on its own port. Scenarios run in parallel, and a development build never writes to another board.
- A change to behavior comes with its scenario.
- The scenarios marked `@old-dashboard` are frozen: nobody updates or adds one. `bddgen` makes no test for that tag unless `ACS_E2E_OLD_DASHBOARD=1` is set when it runs (`e2e/support/features.ts`). The server does not serve their page, so they fail when they run; they leave with that page's code.
- `suite.feature` fails when a scenario that is not marked `@old-dashboard` opens the old page.
- The files of the old page (`internal/dashboard/static/`) are not in the binary and are not served: do not change them. A change to the dashboard's server comes with a Go test, or with a scenario of the page (`internal/dashboard/next/`).
- A new scenario of the dashboard is a scenario of the page at `/next/`.
- The unit tests run in less than two minutes on the machine of the owner. `make test-unit` and `make test-claude-code` give each package a time limit of two minutes (`go test -timeout 2m`), so a slow package fails with its name.
- A unit test of `internal/board` calls `t.Parallel()` first. A test that changes process-wide state (the environment, the working directory, a package variable) cannot, and says so in a comment. `TestMain` sets the git identity for the whole process.

## Skills to load

These skills do not trigger by themselves. Load them explicitly with the Skill tool:

- Before you write or edit Go doc comments: `golang-comments`.
- Before you write a README section, a doc comment, CLI help text or a commit message: `simplified-technical-english`. The file `.ste-glossary` lists the technical terms of this project.

## Design rules

- The engine knows no status names. It reads them from the profile.
- Structure controls if a thing can occur, and who does it: code and the profile. Prose gives the procedure: agent and activity files. A condition that a command can examine is a validator, not an instruction.
- A profile feature that the engine does not do at this time must stop the operation with `ErrNotImplemented`. Do not skip it.
- A `BOARD.log` from an earlier version must continue to fold. If the event format must change, add a migration and a test with a log in the earlier format.
- Only `acs init` and `acs restore` make a log. A checkpoint must continue the previous checkpoint.
- A development build (`make build`, `go build`, `go run`) refuses to write to a project whose `acs.yaml` does not carry `fixture: true`, unless `ACS_ALLOW_LIVE_BOARD=1` is set; a release build (`make install`) ignores this. `Project.checkLiveBoard` is the one guard; it runs ahead of `transact`/`transactTimeout`, and in `board.CheckInit`, ahead of the first file of a project. Every fixture a test makes must set `Fixture: true`, or `board.Init` itself refuses it under `go test`, which is a development build too.

## Comments

- Each exported identifier has a doc comment.
- Other comments only where the intention is not clear from the code.
- A comment tells what the code is and why. It does not tell the history of the code: no task IDs, no "previously", no "this PR".

## Changelog

- A change that a user or a project can see adds one file, `docs/changelog/YYYY-MM-DD-TASK.md`, with the date of writing. Do not add to `docs/CHANGELOG.md`.
- The file has one heading `# TASK: title`, the text, and one line `Adopt: ...` (`Adopt: nothing.` when a project has nothing to change).
- `docs/changelog/README.md` says how to list the entries since a version.

## Git

- Stage explicit paths. Do not use `git add -A` or `git add .`.
- Conventional Commits.
- This repository is personal and on GitHub. Do not put work content in it: no employer names, ticket keys or internal hosts.
