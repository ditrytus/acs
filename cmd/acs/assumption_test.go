package main

import "github.com/ditrytus/acs/internal/board"

// assumeTask records an assumption, as acs assume does.
func assumeTask(p *board.Project, a board.Actor, session, id, text string) error {
	_, err := p.OpenItem(a, session, id, "assumption", map[string]string{"text": text}, false)
	return err
}
