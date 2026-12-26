package dashboard

import "github.com/ditrytus/acs/internal/board"

// assumeTask records an assumption, as acs assume does.
func assumeTask(p *board.Project, a board.Actor, session, id, text string) error {
	_, err := p.OpenItem(a, session, id, "assumption", map[string]string{"text": text}, false)
	return err
}

// rejectAssumption closes assumptions, as a command of the root profile does.
func rejectAssumption(p *board.Project, a board.Actor, id string, seq int, note string) error {
	_, err := p.CloseItems(a, "", id, map[string]string{"assumption": "reject"}, []int{seq}, note)
	return err
}
