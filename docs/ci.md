# CI of the acs repository

This page is about the repository of `acs`, not about a project that `acs`
coordinates.

The workflow `.github/workflows/ci.yml` runs the whole check on GitHub's
hosted runners. It runs on each push to a pull request, drafts included, and
on each push to `main`, but its jobs run only while the repository is public.
While it is private, each job is skipped and uses no runner. A newer push to a
pull request cancels the run that it replaces.

| Job | Runner | What it runs | To be required for a merge |
|---|---|---|---|
| `fast` | Linux | build, format (fails if a file changes), vet, lint, the unit tests, and the unit tests again as inside Claude Code | yes |
| `e2e` | Linux | the end-to-end suite; on a failure, the report and the traces are the artifact `e2e-report` | yes |
| `race` | Linux | the unit tests with the race detector (`make test-race`) | yes |

CI runs on Linux only, so no job examines the code for macOS:

- No job builds, vets, lints or tests `internal/board/process_start_darwin.go`.
- No job runs the macOS branches of the code and of the unit tests, for example
  to bring the window of cmux to the front, or to open a folder.

`make check` on a Mac examines this code.

In CI, only the job `e2e` runs the end-to-end suite.

The job `race` runs on every push too. A data race that it finds shows on the
pull request. A red `race` blocks a merge. The race detector runs in CI only:
a developer does not run the whole suite with it on a local machine, but pushes
and reads the job `race`. To reproduce a red `race`, run the detector on the one
package or test that failed, with the toolchain of `go.mod`.

A merge is to require `fast`, `e2e` and `race`, and the protection of `main` is to
name them. The workflow does not set this protection: the owner sets it in the
settings of the repository. If you rename one of the jobs, change the
protection too.

- The workflow uses no secret, never `pull_request_target`, and its token can
  only read.
- A new test target of `make check` must go into `fast` or `e2e`, in a step
  with no condition that fails when the target fails. A scenario of
  `e2e/features/suite.feature` fails if it does not.
- The check queue of the Makefile does not hold a job: each job has its own
  machine, so its queue is empty.
