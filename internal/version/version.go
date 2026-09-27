// Package version holds the version of the running acs binary.
package version

// Version is the version of the running acs binary: the output of `git
// describe --tags --always --dirty` at build time, wired in by the
// Makefile's install target through a linker flag. It stays "dev" for a
// binary built any other way, such as `go run` or a plain `go build`
// outside make.
var Version = "dev"

// Dev and Release are the two values of [Build].
const (
	Dev     = "dev"
	Release = "release"
)

// Build tells a development build, one a developer runs straight out of a
// worktree, apart from a release build, the one on a machine's own PATH.
// The Makefile's install target sets it to [Release] through a linker
// flag; its build target, and a binary built any other way, such as `go
// run` or a plain `go build`, leave it at [Dev].
var Build = Dev
