package board

import (
	"context"
	"errors"
	"fmt"
)

// ErrNoTerminal is what [Project.OpenTerminal] returns when the project's
// session backend cannot open a plain terminal at a folder.
var ErrNoTerminal = errors.New("this backend cannot open a terminal at a folder")

// A TerminalOpener is the optional part of a [Backend] that can open a plain
// terminal at a folder and bring it to the front, with no session in it. The
// dashboard uses it for "Open in terminal". A backend that has workspaces
// can implement it. The other backends do not, and the dashboard then uses the
// system's terminal application.
type TerminalOpener interface {
	// OpenTerminal opens a terminal named name, with dir as its working
	// folder and no command, and brings it to the front.
	OpenTerminal(ctx context.Context, name, dir string) error
}

// OpenTerminal opens a plain terminal at dir with the project's session
// backend. It returns [ErrNoTerminal] when the backend cannot, and when no
// backend can be chosen, so that [Project.CanOpenTerminal] and OpenTerminal
// agree. It records no event and no session: nothing on the board counts the
// terminal.
func (p *Project) OpenTerminal(ctx context.Context, name, dir string) error {
	b, err := p.chooseSpawnBackend()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoTerminal, err)
	}
	o, ok := b.(TerminalOpener)
	if !ok {
		return ErrNoTerminal
	}
	return o.OpenTerminal(ctx, name, dir)
}

// CanOpenTerminal reports whether the project's session backend implements
// [TerminalOpener].
func (p *Project) CanOpenTerminal() bool {
	b, err := p.chooseSpawnBackend()
	if err != nil {
		return false
	}
	_, ok := b.(TerminalOpener)
	return ok
}
