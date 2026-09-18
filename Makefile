# acs: the Agent Coordination System CLI.

BIN := bin/acs

.PHONY: build install test vet fmt check clean

build:
	go build -o $(BIN) ./cmd/acs

install:
	go install ./cmd/acs

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: fmt vet test

clean:
	rm -rf bin
