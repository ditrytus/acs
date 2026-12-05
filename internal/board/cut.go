package board

import (
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/checkwait"
)

// A Command is a check or a script of a move.
type Command struct {
	// Kind is "check" or "script".
	Kind string `json:"kind"`
	// Name is the command of a check, or the name of a script action.
	Name string `json:"name"`
}

// A Cut lets the caller of one move stop the checks and the scripts of that
// move alone. It also tells which of them runs, and how long the checks waited
// for their turn. By contrast, [StopCommands] stops the commands of every move,
// and no command can start after it. A nil *Cut stops nothing, and its methods
// do nothing.
type Cut struct {
	once sync.Once
	stop chan struct{}

	mu sync.Mutex
	// ended is the wait of the checks that ended, and running that of the
	// check that runs.
	ended, running time.Duration
	command        Command
}

// NewCut returns a Cut for one move (see [Move.Cut]).
func NewCut() *Cut { return &Cut{stop: make(chan struct{})} }

// Stop stops the command of the move that runs, as an interrupt does. No
// later check or action of the move starts. Stop does not wait for the command
// to end.
func (c *Cut) Stop() {
	if c == nil {
		return
	}
	c.once.Do(func() { close(c.stop) })
}

// Waited returns the wait that the checks of the move reported, which their
// time limit does not count.
func (c *Cut) Waited() time.Duration {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ended + c.running
}

func (c *Cut) stopping() <-chan struct{} {
	if c == nil {
		return nil
	}
	return c.stop
}

func (c *Cut) stopped() bool {
	select {
	case <-c.stopping():
		return true
	default:
		return false
	}
}

// Running returns the check or the script of the move that runs, and false
// when none does.
func (c *Cut) Running() (Command, bool) {
	if c == nil {
		return Command{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.command, c.command != Command{}
}

// runs keeps the command that runs; the zero Command says that none does.
func (c *Cut) runs(command Command) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.command = command
}

// report takes the wait that the check that runs has reported so far.
func (c *Cut) report(waited time.Duration) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running = min(waited, checkwait.Max)
}

// endCheck keeps the wait of the check that ended.
func (c *Cut) endCheck() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended, c.running = c.ended+c.running, 0
}
