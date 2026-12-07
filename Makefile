# acs: the Agent Coordination System CLI.

BIN := bin/acs
VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS_BUILD := -X github.com/ditrytus/acs/internal/version.Version=$(VERSION) -X github.com/ditrytus/acs/internal/version.Build=dev
LDFLAGS_INSTALL := -X github.com/ditrytus/acs/internal/version.Version=$(VERSION) -X github.com/ditrytus/acs/internal/version.Build=release

.PHONY: build install test test-unit test-race test-e2e e2e-setup test-claude-code check-queue vet fmt lint hooks check clean

# The heavy targets run through the queue: one holder runs at a time on the
# machine, over every worktree and clone, and the others wait. override keeps
# a command line from taking the queue out.
override QUEUE := bin/checkqueue

$(QUEUE): $(wildcard scripts/checkqueue/*.go internal/checkwait/*.go)
	go build -o $@ ./scripts/checkqueue

# FAKE_CMUX is the stand-in for cmux that the tests start. Its sources are its
# only inputs. The tests of internal/board and the setup of the end-to-end
# suite make this target too.
FAKE_CMUX := bin/fake-cmux

$(FAKE_CMUX): $(wildcard e2e/support/fake-cmux/*.go)
	go build -o $@ ./e2e/support/fake-cmux

# check-queue shows who runs and who waits.
check-queue: $(QUEUE)
	@$(QUEUE) show

# build makes a development build: bin/acs refuses to write to a board that
# is not a fixture (see internal/board.Project.checkLiveBoard).
build:
	go build -ldflags "$(LDFLAGS_BUILD)" -o $(BIN) ./cmd/acs

# install makes a release build, on the machine's own PATH, unaffected by
# the development build's fixture guard.
install:
	go install -ldflags "$(LDFLAGS_INSTALL)" ./cmd/acs

# test runs the unit tests and the end-to-end scenarios.
test: $(QUEUE)
	$(QUEUE) run test -- $(MAKE) test-unit test-e2e

# test-unit gives each package two minutes: a package that hangs or runs
# too long fails with its name and does not hold the queue for the default of ten minutes.
test-unit: $(QUEUE) $(FAKE_CMUX)
	$(QUEUE) run test-unit -- go test -timeout 2m ./...

# test-race runs the unit tests with the race detector. It is what the job
# `race` of CI runs; it is not part of the local routine. On macOS arm64 it
# needs the toolchain of go.mod. The race detector makes the
# tests slower, so each package gets five minutes, not the two of test-unit.
# -count=1 keeps a cached pass from hiding a race.
test-race: $(QUEUE) $(FAKE_CMUX)
	$(QUEUE) run test-race -- go test -race -count=1 -timeout 5m ./...

E2E_STAMP := e2e/node_modules/.setup

# The stamp is newer than e2e/package-lock.json when the setup is current.
# npm ci replaces node_modules, so the stamp is touched after it.
$(E2E_STAMP): e2e/package-lock.json
	cd e2e && npm ci && npx playwright install chromium
	touch $(E2E_STAMP)

# e2e-setup runs the setup of the end-to-end scenarios by hand. test-e2e does
# the same when the setup is missing or old.
e2e-setup: $(E2E_STAMP)

# test-e2e runs the Gherkin scenarios under e2e/ with Playwright. The run
# builds bin/acs itself.
test-e2e: $(E2E_STAMP) $(QUEUE) $(FAKE_CMUX)
	$(QUEUE) run test-e2e -- sh -c 'cd e2e && npx tsc --noEmit -p . && npx bddgen && npx playwright test'

# test-claude-code re-runs the suite as if it ran inside a real Claude Code
# session. A test that does not isolate its own actor with t.Setenv, and
# so depends on the shell it runs in, fails here, even when "test" above
# passes.
test-claude-code: $(QUEUE) $(FAKE_CMUX)
	$(QUEUE) run test-claude-code -- env CLAUDECODE=1 CLAUDE_CODE_SESSION_ID=test-claude-code-session CLAUDE_CODE_ENTRYPOINT=cli go test -timeout 2m ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

# lint runs golangci-lint with the config in .golangci.yml.
# --allow-parallel-runners lets lints in several worktrees run at the same time:
# without it, a second run waits 5 s for the lock in the temporary directory,
# then exits with an error.
lint:
	@command -v golangci-lint >/dev/null || { echo "golangci-lint is missing; install it: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2"; exit 1; }
	golangci-lint run --allow-parallel-runners ./...

# hooks points this clone, and so every worktree of it, at the versioned
# hooks in .githooks.
hooks:
	git config core.hooksPath .githooks

# check takes one place for all its tests, from the first to the last.
check: fmt vet lint $(QUEUE)
	$(QUEUE) run check -- $(MAKE) test test-claude-code

clean:
	rm -rf bin
