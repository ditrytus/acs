package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// A write holds the lock of the log, so its refusal of a log that does not
// agree with the profile must not ask for the lock again.
func TestAWriteOnAnOldLogWithNoLegacyMapIsRefusedAndDoesNotHang(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(TypeTaskAssumed, task.ID, TaskAssumed{Text: "old"})
		e.Actor = developer.Name
		return []eventlog.Event{e}, err
	}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.NoteTask(developer, task.ID, "a note") }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "old assumption events") || !strings.Contains(err.Error(), "BOARD.log line") {
			t.Errorf("NoteTask = %v, want a refusal that names the old events and the line", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the write did not return")
	}
}

// remarkType returns a type of items whose one outcome has the restrict r.
func remarkType(r ...string) *profile.ItemType {
	return &profile.ItemType{
		Args:     map[string]profile.ItemArg{"text": {Kind: profile.ItemArgText, Required: true, Help: "what"}},
		Open:     profile.ItemOpen{Restrict: profile.Actors{profile.ActorAny}},
		Outcomes: map[string]profile.ItemOutcome{"seen": {Restrict: r}},
		Show:     profile.ItemShow{Card: true},
	}
}

func TestACardOffersWhatTheHumanMayChooseOnTheTask(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	draft := taskState(t, p, task.ID)
	owner := p.Status(draft).Owner
	for _, tc := range []struct {
		restrict string
		want     bool
	}{
		{profile.ActorHuman, true},
		{profile.ActorAny, true},
		{profile.ActorOwner, owner == profile.ActorHuman},
		{"developer", false},
	} {
		p.Profile.Items["remark"] = remarkType(tc.restrict)
		got := p.cardOutcomes(draft, &Item{Type: "remark", Actor: developer.Name})
		if (len(got) > 0) != tc.want {
			t.Errorf("restrict %s on a task of %s: card outcomes %v, want a card: %v", tc.restrict, owner, got, tc.want)
		}
	}
	p.Profile.Items["remark"] = remarkType(profile.ActorHuman)
	p.Profile.Items["remark"].Outcomes["retract"] = profile.ItemOutcome{Restrict: profile.Actors{profile.ActorOpener, profile.ActorHuman}}
	if got := p.cardOutcomes(draft, &Item{Type: "remark"}); !slices.Equal(got, []string{"seen"}) {
		t.Errorf("card outcomes = %v, want only the one that is not for the opener", got)
	}
}

func TestTheRestrictOfAnItemType(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	p.Profile.Items["remark"] = remarkType(profile.ActorOwner)
	open := func(a Actor, session string, args map[string]string) (int, error) {
		return p.OpenItem(a, session, task.ID, "remark", args, false)
	}
	text := map[string]string{"text": "x"}
	for name, args := range map[string]map[string]string{"an unknown argument": {"text": "x", "size": "1"}, "no required argument": {}} {
		if _, err := open(developer, task.ID, args); err == nil {
			t.Errorf("open with %s must be refused", name)
		}
	}
	seq, err := open(developer, task.ID, text)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.CloseItem(developer, "OTHER-1", task.ID, seq, "seen", ""); err == nil {
		t.Error("an owner on another task must not close")
	}
	if err := p.CloseItem(developer, task.ID, task.ID, seq, "seen", ""); err != nil {
		t.Errorf("the owner of the status: %v", err)
	}

	p.Profile.Items["remark"] = remarkType(profile.ActorOpener)
	if seq, err = open(developer, task.ID, text); err != nil {
		t.Fatal(err)
	}
	if err := p.CloseItem(coordinator, "", task.ID, seq, "seen", ""); err == nil {
		t.Error("an actor that did not open the item must not close it")
	}
	if err := p.CloseItem(developer, "", task.ID, seq, "seen", ""); err != nil {
		t.Errorf("the opener, for the project: %v", err)
	}

	p.Profile.Items["remark"] = remarkType(profile.ActorProject)
	if seq, err = open(developer, task.ID, text); err != nil {
		t.Fatal(err)
	}
	if err := p.CloseItem(coordinator, task.ID, task.ID, seq, "seen", ""); err == nil {
		t.Error("a session on a task is not a session of the project")
	}
	if err := p.CloseItem(coordinator, "", task.ID, seq, "seen", ""); err != nil {
		t.Errorf("a session of the project: %v", err)
	}
}

func TestAssumeObeysWhoMayOpen(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	p.Profile.Items[assumptionType].Open.Restrict = profile.Actors{profile.ActorOwner}
	if err := assumeTask(p, developer, "OTHER-1", task.ID, "a default"); err == nil {
		t.Error("an owner on another task must not assume")
	}
	if err := assumeTask(p, developer, task.ID, task.ID, "a default"); err != nil {
		t.Error(err)
	}
}

func TestCloseItemsClosesEachItemOfTheTypeOnce(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Profile.Items["remark"] = remarkType(profile.ActorAny)
	task := mustCreate(t, p, "work")
	if err := assumeTask(p, developer, "", task.ID, "a default"); err != nil {
		t.Fatal(err)
	}
	remark, err := p.OpenItem(developer, "", task.ID, "remark", map[string]string{"text": "a remark"}, false)
	if err != nil {
		t.Fatal(err)
	}
	assumed := taskState(t, p, task.ID).Items[0].Seq
	_, err = p.CloseItems(human, "", task.ID, map[string]string{assumptionType: outcomeAcknowledge}, []int{assumed, remark}, "")
	if want := fmt.Sprintf("%s has no assumption #%d", task.ID, remark); err == nil || err.Error() != want {
		t.Errorf("an item of another type = %v, want %q", err, want)
	}
	if got := len(taskState(t, p, task.ID).OpenItems()); got != 2 {
		t.Errorf("open items = %d after a refused close, want 2", got)
	}
	if err := ackTask(p, human, task.ID, []int{assumed, assumed}); err != nil {
		t.Errorf("ack of a repeated number: %v", err)
	}
	err = ackTask(p, human, task.ID, nil)
	if want := task.ID + " has no open assumption"; err == nil || err.Error() != want {
		t.Errorf("ack with nothing open = %v, want %q", err, want)
	}
}

func TestASavedStateOfAnotherLegacyMapIsNotUsed(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Profile.Legacy = legacyAssumptions
	if !p.sameLegacy(SavedHeader{Legacy: map[string]string{profile.LegacyAssumption: assumptionType}}) {
		t.Error("a state of the same map must be used")
	}
	if p.sameLegacy(SavedHeader{Legacy: map[string]string{profile.LegacyAssumption: "default"}}) {
		t.Error("a state of another map must not be used")
	}
}

func TestNeedsYouNamesTheTextWhenACloseGivesAnAnswer(t *testing.T) {
	t.Parallel()
	typ := remarkType(profile.ActorAny)
	typ.Response = profile.ItemResponseText
	outcomes := []string{"seen"}
	typ.Outcomes = map[string]profile.ItemOutcome{"seen": {Restrict: profile.Actors{profile.ActorHuman}, Command: "reply"}}
	c := cardItem{Task: &Task{ID: "T-1"}, Item: &Item{Seq: 3}, Type: typ, Outcomes: outcomes}
	if got, want := c.command(), "acs reply T-1 3 NOTE"; got != want {
		t.Errorf("command = %q, want %q", got, want)
	}
}

// pickType is a type whose options the opener gives.
func pickType() *profile.ItemType {
	return &profile.ItemType{
		Args:     map[string]profile.ItemArg{"colors": {Kind: profile.ItemArgOptions, Required: true, Help: "the colors"}},
		Open:     profile.ItemOpen{Restrict: profile.Actors{profile.ActorAny}},
		Response: profile.ItemResponseChoice,
		Outcomes: map[string]profile.ItemOutcome{
			"picked":   {Restrict: profile.Actors{profile.ActorHuman}},
			"withdraw": {Restrict: profile.Actors{profile.ActorOpener, profile.ActorHuman}, Note: profile.ItemNoteRequired},
		},
		Show: profile.ItemShow{Card: true},
	}
}

func TestAnItemClosesWithAnOptionOfItsOpener(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Profile.Items["pick"] = pickType()
	task := mustCreate(t, p, "work")
	seq, err := p.OpenItem(developer, "", task.ID, "pick", map[string]string{"colors": "red, deep-blue"}, false)
	if err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	card := p.NeedsYouView(s).Items[0]
	want := []ItemChoice{{Name: "red", Label: "red"}, {Name: "deep-blue", Label: "deep-blue"}}
	if !slices.Equal(card.Outcomes, want) {
		t.Errorf("card offers %v, want %v", card.Outcomes, want)
	}

	for _, word := range []string{"green", "picked"} {
		want := fmt.Sprintf("pick #%d does not close with %q: give one of its options (red, deep-blue), or the outcome withdraw", seq, word)
		if err := p.CloseItem(human, "", task.ID, seq, word, ""); err == nil || err.Error() != want {
			t.Errorf("close with %q = %v, want %q", word, err, want)
		}
	}
	if err := p.CloseItem(human, "", task.ID, seq, "deep-blue", "the sea"); err != nil {
		t.Fatal(err)
	}
	item := taskState(t, p, task.ID).Items[0]
	if item.Outcome != "picked" || p.ItemState(item) != "deep-blue" {
		t.Errorf("outcome %q, state %q, want picked and deep-blue", item.Outcome, p.ItemState(item))
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if line, want := Describe(events[len(events)-1]), "with deep-blue: the sea"; !strings.Contains(line, want) {
		t.Errorf("history = %q, want %q", line, want)
	}
}

func TestAnOptionIsNotAnOutcomeOfTheType(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Profile.Items["pick"] = pickType()
	task := mustCreate(t, p, "work")
	for colors, want := range map[string]string{
		"red,,blue": "empty option",
		"red,red":   "twice",
		"withdraw":  "name of an outcome",
		"one\ntwo":  "must be one line",
		"a\x1bb":    "must be one line",
		"a\x03":     "must be one line",
		"open":      "a word for the state",
		"withdrawn": "a word for the state",
	} {
		_, err := p.OpenItem(developer, "", task.ID, "pick", map[string]string{"colors": colors}, false)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("open with %q = %v, want %q", colors, err, want)
		}
	}
}

func TestACardOfAChoiceLabelsEachOutcome(t *testing.T) {
	t.Parallel()
	p := personal(t)
	found := remarkType(profile.ActorHuman)
	found.Response = profile.ItemResponseChoice
	found.Outcomes = map[string]profile.ItemOutcome{
		"new-task":   {Restrict: profile.Actors{profile.ActorHuman}},
		"not-at-all": {Restrict: profile.Actors{profile.ActorHuman}},
	}
	p.Profile.Items["found"] = found
	task := mustCreate(t, p, "work")
	seq, err := p.OpenItem(developer, "", task.ID, "found", map[string]string{"text": "no test"}, false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	want := []ItemChoice{{Name: "new-task", Label: "new task"}, {Name: "not-at-all", Label: "not at all"}}
	if got := p.NeedsYouView(s).Items[0].Outcomes; !slices.Equal(got, want) {
		t.Errorf("card offers %v, want %v", got, want)
	}
	md := p.needsYou(s)
	if line := fmt.Sprintf("`acs item close %s %d OUTCOME` (OUTCOME: new-task, not-at-all)", task.ID, seq); !strings.Contains(md, line) {
		t.Errorf("board does not have %q:\n%s", line, md)
	}
}
