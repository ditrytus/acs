# acs: the Agent Coordination System CLI.

BIN := bin/acs
VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS_BUILD := -X github.com/ditrytus/acs/internal/version.Version=$(VERSION) -X github.com/ditrytus/acs/internal/version.Build=dev
LDFLAGS_INSTALL := -X github.com/ditrytus/acs/internal/version.Version=$(VERSION) -X github.com/ditrytus/acs/internal/version.Build=release

.PHONY: build install test test-claude-code vet fmt check clean

# build makes a development build: bin/acs refuses to write to a board that
# is not a fixture (see internal/board.Project.checkLiveBoard).
build:
	go build -ldflags "$(LDFLAGS_BUILD)" -o $(BIN) ./cmd/acs

# install makes a release build, on the machine's own PATH, unaffected by
# the development build's fixture guard.
install:
	go install -ldflags "$(LDFLAGS_INSTALL)" ./cmd/acs

test:
	go test ./...

# test-claude-code re-runs the suite as if it ran inside a real Claude Code
# session. A test that does not isolate its own actor with t.Setenv, and
# so depends on the shell it runs in, fails here, even when "test" above
# passes.
test-claude-code:
	CLAUDECODE=1 CLAUDE_CODE_SESSION_ID=test-claude-code-session CLAUDE_CODE_ENTRYPOINT=cli go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: fmt vet test test-claude-code

clean:
	rm -rf bin
