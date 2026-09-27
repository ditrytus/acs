# acs: the Agent Coordination System CLI.

BIN := bin/acs
VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -X github.com/ditrytus/acs/internal/version.Version=$(VERSION)

.PHONY: build install test test-claude-code vet fmt check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/acs

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/acs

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
