package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ditrytus/acs/internal/version"
)

// allowLiveBoardEnv is the environment variable that lets a development
// build write to a project whose acs.yaml does not carry [Config.Fixture],
// for a proof the developer chooses to run against a live board.
const allowLiveBoardEnv = "ACS_ALLOW_LIVE_BOARD"

// ErrLiveBoard means that a development build refused to write to a
// project that is not a fixture. See [Project.checkLiveBoard].
var ErrLiveBoard = errors.New("a development build refuses to write to a board that is not a fixture")

// checkLiveBoard refuses a write from a development build ([version.Build]
// other than [version.Release]) against a project whose acs.yaml does not
// carry `fixture: true` ([Config.Fixture]), unless [allowLiveBoardEnv] is
// "1". A binary a developer builds in a worktree, with `make build`, `go
// build` or `go run`, can otherwise write to any board that ACS_BOARD or
// -C names, including a live one its own shell inherits by accident. A
// release build, `make install`, ignores this.
//
// [Project.transact] and [Project.transactTimeout] call checkLiveBoard
// before they take the log's lock, so a read, which never reaches either,
// is unaffected.
func (p *Project) checkLiveBoard() error {
	if version.Build == version.Release || p.Config.Fixture || os.Getenv(allowLiveBoardEnv) == "1" {
		return nil
	}
	return fmt.Errorf(`%w: %s; add "fixture: true" to it, or set %s=1 for this one command`,
		ErrLiveBoard, filepath.Join(p.Root, ConfigFile), allowLiveBoardEnv)
}
