package board

import "github.com/ditrytus/acs/internal/profile"

// assumeTask records an assumption, as acs assume does.
func assumeTask(p *Project, a Actor, session, id, text string) error {
	_, err := p.OpenItem(a, session, id, assumptionType, map[string]string{profile.ItemTextArg: text}, false)
	return err
}

// ackTask closes assumptions, as a command of the root profile does.
func ackTask(p *Project, a Actor, id string, seqs []int) error {
	_, err := p.CloseItems(a, "", id, map[string]string{assumptionType: outcomeAcknowledge}, seqs, "")
	return err
}

// rejectAssumption closes assumptions, as a command of the root profile does.
func rejectAssumption(p *Project, a Actor, id string, seq int, note string) error {
	_, err := p.CloseItems(a, "", id, map[string]string{assumptionType: outcomeReject}, []int{seq}, note)
	return err
}

// withdrawAssumption closes assumptions, as a command of the root profile does.
func withdrawAssumption(p *Project, a Actor, session, id string, seq int, note string) error {
	_, err := p.CloseItems(a, session, id, map[string]string{assumptionType: profile.ItemOutcomeWithdraw}, []int{seq}, note)
	return err
}
