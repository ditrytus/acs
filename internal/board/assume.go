package board

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
)

// The type and the outcomes that the commands acs assume, ack, reject and
// withdraw, and the translation of the old assumption events, work on.
const (
	assumptionType     = "assumption"
	outcomeAcknowledge = "acknowledge"
	outcomeReject      = "reject"
	outcomeWithdraw    = "withdraw"
)

// shortClose gives the command of acs that closes an item of a type with an
// outcome, for the types that have short commands.
var shortClose = map[string]map[string]string{
	assumptionType: {outcomeAcknowledge: "ack", outcomeReject: "reject", outcomeWithdraw: "withdraw"},
}

// openedVerb is the word for what the opener of an item of a type did.
var openedVerb = map[string]string{assumptionType: "assumed"}

// openAssumptionSeqs returns the ids of the open assumptions of t.
func openAssumptionSeqs(t *Task) []int {
	var seqs []int
	for _, i := range t.OpenItems() {
		if i.Type == assumptionType {
			seqs = append(seqs, i.Seq)
		}
	}
	return seqs
}

// AssumeTask opens an item of the type assumption: an actor met a question
// with a safe default, took it, and continued, instead of stopping to ask.
// Unlike a note, an assumption is not a content event for
// [Task.staleApprovals]: it changes nothing that the task says, so it does not
// cancel an approval.
func (p *Project) AssumeTask(a Actor, id, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the assumption is empty")
	}
	_, err := p.OpenItem(a, "", id, assumptionType, map[string]string{itemTextArg: text})
	return err
}

// AckTask acknowledges the open assumptions of a task named by seqs, or, with
// seqs empty, all of them. Only a human can acknowledge.
func (p *Project) AckTask(a Actor, id string, seqs []int) error {
	if !a.IsHuman() {
		return fmt.Errorf("only a human can acknowledge an assumption; you are %s", a.Name)
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		open := map[int]bool{}
		for _, seq := range openAssumptionSeqs(t) {
			open[seq] = true
		}
		want := seqs
		if len(want) == 0 {
			want = openAssumptionSeqs(t)
		}
		if len(want) == 0 {
			return nil, fmt.Errorf("%s has no open assumption", t.ID)
		}
		var out []eventlog.Event
		for _, seq := range want {
			if !open[seq] {
				return nil, fmt.Errorf("%s has no open assumption #%d", t.ID, seq)
			}
			open[seq] = false
			e, err := p.closeEvent(actorOnTask{Actor: a}, t, seq, outcomeAcknowledge, "")
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, nil
	})
	return p.explain(err)
}

// RejectAssumption records that the human refuses the open assumption seq of a
// task, with a note that says why. It closes the assumption and moves nothing;
// the coordinator decides what follows. Only a human can reject, on a task in
// any status.
func (p *Project) RejectAssumption(a Actor, id string, seq int, note string) error {
	if !a.IsHuman() {
		return fmt.Errorf("only a human can reject an assumption; you are %s", a.Name)
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return errors.New("the rejection needs a note that says why")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(openAssumptionSeqs(t), seq) {
			return nil, fmt.Errorf("%s has no open assumption #%d", t.ID, seq)
		}
		e, err := p.closeEvent(actorOnTask{Actor: a}, t, seq, outcomeReject, note)
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// WithdrawAssumption records that the open assumption seq of a task no longer
// holds, and note says why. The human can withdraw, and so can the agent type
// that recorded the assumption, from a session on that task or for the
// project. session is the task of the caller's session, empty for a project
// session.
func (p *Project) WithdrawAssumption(a Actor, session, id string, seq int, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return errors.New("the withdrawal needs a note that says why")
	}
	return p.closeAssumption(a, session, id, seq, outcomeWithdraw, note)
}

func (p *Project) closeAssumption(a Actor, session, id string, seq int, outcome, note string) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		if i := t.Item(seq); i == nil || i.Type != assumptionType {
			return nil, fmt.Errorf("%s has no assumption #%d", t.ID, seq)
		}
		e, err := p.closeEvent(actorOnTask{Actor: a, session: session}, t, seq, outcome, note)
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

func withArticle(noun string) string {
	if noun != "" && strings.ContainsRune("aeiou", rune(noun[0])) {
		return "an " + noun
	}
	return "a " + noun
}
