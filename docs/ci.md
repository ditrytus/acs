# CI of the acs repository

This page is about the repository of `acs`, not about a project that `acs`
coordinates.

The workflow `.github/workflows/ci.yml` runs the whole check on GitHub's
hosted runners. It runs on each push to a pull request, drafts included, and
on each push to `main`. A newer push to a pull request cancels the run that
it replaces.

| Job | Runner | What it runs | To be required for a merge |
|---|---|---|---|
| `fast` | Linux | build, format (fails if a file changes), vet, lint, the unit tests, and the unit tests again as inside Claude Code | yes |
| `e2e` | Linux | the end-to-end suite; on a failure, the report and the traces are the artifact `e2e-report` | yes |
| `macos` | macOS | the unit tests and the end-to-end suite | no |

The workflow does not protect `main`. The owner sets the protection in the
settings of the repository, which GitHub offers for this account only when the
repository is public. The protection must require the jobs by the names `fast`
and `e2e`. Set it after both jobs pass on `main`. If you rename one of them,
change the protection too.

The job `macos` has `continue-on-error`: a run can succeed while the check of
`macos` shows a failure.

- The jobs run only while the repository is public. While it is private, each
  job is skipped and uses no runner.
- The workflow uses no secret, never `pull_request_target`, and its token can
  only read.
- A new test target of `make check` must also go into a job. A scenario of
  `e2e/features/suite.feature` fails if it does not.
- The check queue of the Makefile does not hold a job: each job has its own
  machine, so its queue is empty.
