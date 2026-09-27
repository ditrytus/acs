// Package version holds the version of the running acs binary.
package version

// Version is the version of the running acs binary: the output of `git
// describe --tags --always --dirty` at build time, wired in by the
// Makefile's install target through a linker flag. It stays "dev" for a
// binary built any other way, such as `go run` or a plain `go build`
// outside make.
var Version = "dev"
