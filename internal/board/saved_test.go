package board

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

const savedVersion = "v-test"

// savedFixture returns a project whose log holds an event of each type, and
// the events of that log. The log has a session that was spawned while an
// agent had the task, and that the profile does not give back its status.
func savedFixture(t *testing.T) (*Project, []eventlog.Event) {
	t.Helper()
	p := followProject(t)
	scenarioLog(t, p)
	id := "T-1"
	priority := 0
	stopWork := []harness.BackgroundWork{{Kind: "task", ID: "bg-1", Text: "a job"}}
	appendBatch := func(batch []eventlog.Event) {
		t.Helper()
		if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) { return batch, nil }); err != nil {
			t.Fatal(err)
		}
	}
	ev := func(typ, subject, actor, session string, data any) eventlog.Event {
		t.Helper()
		e, err := eventlog.New(typ, subject, data)
		if err != nil {
			t.Fatal(err)
		}
		e.Actor, e.ActorSession = actor, session
		return e
	}
	appendBatch([]eventlog.Event{
		ev(TypeProjectAdopted, "", "human", "", ProjectAdopted{Version: "v1"}),
		ev(TypeTaskCreated, "T-9", "human", "", TaskCreated{ID: "T-9", Title: "zero priority", Type: "feature", Workflow: "delivery", Status: "new", After: []string{id}, StackedOn: id, Body: "b", Priority: &priority}),
		ev(TypeApprovalGiven, id, "human", "", ApprovalGiven{Note: "ok"}),
		ev(TypeApprovalGiven, id, "reviewer", "", ApprovalGiven{}),
		ev(TypeTaskNoted, id, "developer", "", TaskNoted{Text: "after the approvals"}),
		ev(TypeTaskLabeled, id, "human", "", TaskLabeled{Labels: map[string]string{"emoji": "x"}}),
		ev(TypeTaskAssumed, id, "developer", "", TaskAssumed{Text: "to reject"}),
		ev(TypeItemOpened, id, "developer", "", ItemOpened{Type: assumptionType, Args: map[string]string{"text": "a new item"}}),
		ev(TypeCheckRan, id, "developer", "", CheckRan{Command: "make", Pass: true}),
		ev(TypeSessionSpawned, id, "coordinator", "", SessionSpawned{Agent: "developer", Backend: "none", Ref: "r1", PromptHash: "h"}),
	})
	// The move and the agent.spawn event that started the session share one
	// time, so the move gives the session a status that its agent does not own.
	rejected := len(mustRead(t, p)) - 5
	appendBatch([]eventlog.Event{
		ev(TypeTaskAssumptionRejected, id, "human", "", TaskAssumptionRejected{Sequence: rejected, Note: "no"}),
		ev(TypeItemClosed, id, "human", "", ItemClosed{Item: rejected + 1, Outcome: outcomeAcknowledge}),
		ev(TypeActionRan, id, "coordinator", "", ActionRan{Action: "agent.spawn", Pass: true, SpawnRef: "r1", Spawned: "started", Workdir: "/w", Branch: "b", BranchFrom: "main"}),
		ev(TypeTaskMoved, id, "developer", "", TaskMoved{From: "in-progress", To: "review", Transition: "hand-over"}),
	})
	appendBatch([]eventlog.Event{
		ev(TypeTaskAsked, id, "developer", "", TaskAsked{Kind: "decision", From: "review", To: "awaiting-decision", Question: "which?"}),
		ev(TypeTaskReturnDeferred, id, "developer", "", TaskReturnDeferred{From: "awaiting-decision", To: "review", Reason: "limit"}),
		ev(TypeTaskAnswered, id, "human", "", TaskAnswered{From: "awaiting-decision", To: "review", Answer: "this one"}),
		ev(TypeApprovalGiven, id, "human", "", ApprovalGiven{Note: "again"}),
		ev(TypeApprovalGiven, id, "reviewer", "", ApprovalGiven{}),
		ev(TypeTaskNoted, id, "developer", "", TaskNoted{Text: "after the approvals again"}),
		ev(TypeSessionStarted, id, "developer", "s-1", SessionStarted{SessionID: "s-1", PID: 42, PIDStarted: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)}),
		ev(TypeSessionTurnStarted, id, "developer", "s-1", SessionTurnStarted{SessionID: "s-1", Text: "go", TurnID: "turn-1", Origin: harness.OriginHuman}),
		ev(TypeSessionPromptQueued, id, "developer", "s-1", SessionPromptQueued{SessionID: "s-1", TurnID: "turn-2"}),
		ev(TypeSessionWaiting, id, "developer", "s-1", SessionWaiting{SessionID: "s-1", Message: "which?"}),
		ev(TypeSessionCommandRefused, id, "developer", "s-1", SessionCommandRefused{}),
		ev(TypeSessionStopped, id, "developer", "s-1", SessionStopped{SessionID: "s-1", MessageTail: "done", Background: &stopWork}),
		ev(TypeSessionEnded, id, "developer", "s-2", SessionEnded{SessionID: "s-2", Reason: "gone"}),
		ev(TypeSessionPromptAcked, id, "developer", "", SessionPromptAcked{Agent: "developer", OldHash: "h", NewHash: "h2"}),
		ev(TypeSessionUnwatched, id, "coordinator", "", SessionUnwatched{}),
		ev(TypeSessionClosed, id, "coordinator", "", SessionClosed{Backend: "none", Ref: "r1", Result: "closed"}),
		ev(TypeSessionStarted, "", "coordinator", "p-1", SessionStarted{SessionID: "p-1"}),
		ev(TypeTaskNoted, "T-9", "human", "", TaskNoted{Text: "priority: 4"}),
	})
	events := mustRead(t, p)
	have := map[string]bool{}
	for _, e := range events {
		have[e.ShortType()] = true
	}
	for _, e := range everyEvent(t) {
		if !have[e.ShortType()] {
			t.Fatalf("the fixture log holds no %s event: add one", e.ShortType())
		}
	}
	return p, events
}

// coverOfLog returns the cover of the first n lines of the log of p, which
// holds one event on each line.
func coverOfLog(t *testing.T, p *Project, n int) eventlog.Cover {
	t.Helper()
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	c := eventlog.Cover{Count: n, Lines: n}
	for _, line := range logLines(data)[:n] {
		c.Offset += int64(len(line))
		c.LastLen, c.LastSum = len(line), sha256.Sum256([]byte(line))
	}
	return c
}

// savedAt encodes the fold of the first n events of the log, as the profile of
// p reads it, and returns the file.
func savedAt(t *testing.T, p *Project, events []eventlog.Event, n int) []byte {
	t.Helper()
	s, err := p.fold(events[:n:n])
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeState(s, SavedHeader{Version: savedVersion, Cover: coverOfLog(t, p, n)})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// restored reads the file the way a command would: decode it, read the log
// from the byte that it covers, apply the tail and run the profile step.
func restored(t *testing.T, p *Project, data []byte) *State {
	t.Helper()
	s, h, err := DecodeState(data, savedVersion)
	if err != nil {
		t.Fatal(err)
	}
	tail, _, ok, err := p.Log.ReadFrom(h.Cover)
	if err != nil || !ok {
		t.Fatalf("the log does not hold the cover: ok=%v err=%v", ok, err)
	}
	got, err := p.RestoreState(s, tail)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestASavedStateAtEachPrefixWithTheRestAppliedEqualsAFullRead(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	want, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n <= len(events); n++ {
		got := restored(t, p, savedAt(t, p, events, n))
		if err := DiffStates(got, want); err != nil {
			t.Fatalf("saved after %d of %d events (%s): %v", n, len(events), lastType(events, n), err)
		}
	}
}

func lastType(events []eventlog.Event, n int) string {
	if n == 0 {
		return "none"
	}
	return events[n-1].ShortType()
}

func TestTheFoldKeepsTheSpawnStatusThatTheLogRecorded(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	s, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	sessions := s.Tasks["T-1"].Sessions
	if len(sessions) != 2 {
		t.Fatalf("sessions = %+v, want two", sessions)
	}
	if got := sessions[1]; got.recordedSpawnStatus != "review" || got.SpawnStatus != "in-progress" {
		t.Errorf("recordedSpawnStatus = %q, SpawnStatus = %q, want review and in-progress: the developer does not own review, so the session takes the status of the one before it", got.recordedSpawnStatus, got.SpawnStatus)
	}
}

func TestASavedStateHoldsNothingFromTheProfile(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	var saved [][]byte
	for n := 0; n <= len(events); n++ {
		saved = append(saved, savedAt(t, p, events, n))
	}

	// The profile now names the workflow "shipping" and the developer owns
	// the status "review".
	renameWorkflow(p, "delivery", "shipping", true)
	review := p.Profile.Workflows["shipping"].Statuses["review"]
	review.Owner = "developer"
	p.Profile.Workflows["shipping"].Statuses["review"] = review
	want, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	if got := want.Tasks["T-1"].Sessions[1].SpawnStatus; got != "review" {
		t.Fatalf("a full read gives SpawnStatus %q, want review under the new owner", got)
	}
	var withSession int
	for n, data := range saved {
		s, _, err := DecodeState(data, savedVersion)
		if err != nil {
			t.Fatal(err)
		}
		if task := s.Tasks["T-1"]; task != nil && len(task.Sessions) == 2 && task.Sessions[1].recordedSpawnStatus == "review" {
			withSession++
		}
		got := restored(t, p, data)
		if err := DiffStates(got, want); err != nil {
			t.Fatalf("a state saved after %d events under the old profile differs from a full read under the new one: %v", n, err)
		}
	}
	if withSession == 0 {
		t.Fatal("no saved state holds the session that the new owner changes: the test proves nothing")
	}
}

func TestSettlingATaskAgainTakesTheSpawnStatusFromTheLogNotFromTheLastSettle(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	s, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	task := s.Tasks["T-1"]
	if got := task.Sessions[1].SpawnStatus; got != "in-progress" {
		t.Fatalf("SpawnStatus = %q, want in-progress before the owner changes", got)
	}
	review := p.Profile.Workflows["delivery"].Statuses["review"]
	review.Owner = "developer"
	p.Profile.Workflows["delivery"].Statuses["review"] = review
	if err := p.settle(task); err != nil {
		t.Fatal(err)
	}
	if got := task.Sessions[1].SpawnStatus; got != "review" {
		t.Fatalf("SpawnStatus = %q, want review: the log recorded it and the developer now owns it", got)
	}
}

func TestAStateSavedUnderARenamedWorkflowReadsUnderTheFormerName(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	renameWorkflow(p, "delivery", "shipping", true)
	data := savedAt(t, p, events, len(events))
	if got := restored(t, p, data).Tasks["T-1"].Workflow; got != "shipping" {
		t.Fatalf("Workflow = %q, want shipping", got)
	}

	renameWorkflow(p, "shipping", "delivery", false)
	want, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	got := restored(t, p, data)
	if err := DiffStates(got, want); err != nil {
		t.Fatalf("a state saved under the new name differs from a full read under the old one: %v", err)
	}
}

func TestEveryFieldOfTheStateIsKnownToTheEncoder(t *testing.T) {
	t.Parallel()
	s := filledState(t)
	data, err := EncodeState(s, SavedHeader{Version: savedVersion})
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := DecodeState(data, savedVersion)
	if err != nil {
		t.Fatal(err)
	}
	if err := DiffStates(got, s); err != nil {
		t.Fatalf("a field of the state is not in the saved form, or changed on the way: %v. Add it to the mirror types in saved.go", err)
	}
}

// filledState returns a state with two tasks in which every field has a value
// of its own that is not the zero value, but for the raw events.
func filledState(t *testing.T) *State {
	t.Helper()
	f := &filler{t: t}
	s := &State{Tasks: map[string]*Task{}, Order: []string{"A-2", "A-1"}}
	f.fill(reflect.ValueOf(&s.projectHooks).Elem(), "projectHooks")
	fixHooks(&s.projectHooks)
	f.fill(reflect.ValueOf(&s.adopted).Elem(), "adopted")
	f.fill(reflect.ValueOf(&s.adoptedAt).Elem(), "adoptedAt")
	f.fill(reflect.ValueOf(&s.unwatched).Elem(), "unwatched")
	s.unwatched["another"] = s.adoptedAt.Add(time.Hour)
	for _, id := range s.Order {
		task := &Task{}
		f.fill(reflect.ValueOf(task).Elem(), id)
		task.ID = id
		// A saved state has no profile: it holds what the log recorded.
		task.Workflow = task.recordedWorkflow
		for i := range task.Sessions {
			task.Sessions[i].SpawnStatus = task.Sessions[i].recordedSpawnStatus
		}
		s.Tasks[id] = task
		fixHooks(&task.hooks)
	}
	return s
}

// fixHooks makes the order of f name the sessions of f, as the fold does.
func fixHooks(f *hookFold) {
	f.order = f.order[:0]
	for k, hs := range f.byKey {
		hs.agent, hs.id = k.agent, k.id
		f.order = append(f.order, k)
	}
	sort.Slice(f.order, func(i, j int) bool { return f.order[i].id < f.order[j].id })
}

// A filler gives each leaf of a value a number of its own. It fails the test on
// a kind that it cannot fill, so a field of a new kind is not left at zero.
type filler struct {
	t *testing.T
	n int
}

func (f *filler) fill(v reflect.Value, path string) {
	f.n++
	v = open(v)
	switch {
	case v.Type() == timeType:
		v.Set(reflect.ValueOf(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(f.n) * time.Hour)))
		return
	case v.Type() == eventType:
		e, _ := eventlog.New("task.noted", "A-1", map[string]int{"n": f.n})
		e.Sequence, e.Actor = fmt.Sprintf("%012d", f.n), path
		v.Set(reflect.ValueOf(e))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(fmt.Sprintf("%s#%d", path, f.n))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(f.n))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(f.n))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(f.n) + 0.5)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if name := v.Type().Field(i).Name; name != "events" && name != "src" {
				f.fill(v.Field(i), path+"."+name)
			}
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			f.fill(v.Index(i), fmt.Sprintf("%s[%d]", path, i))
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := 0; i < 2; i++ {
			f.fill(v.Index(i), fmt.Sprintf("%s[%d]", path, i))
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		f.fill(k, path+".key")
		f.fill(e, path+".value")
		v.SetMapIndex(k, e)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		f.fill(v.Elem(), path)
	default:
		f.t.Fatalf("%s has the kind %s, which the test cannot fill: teach it, so that the encoder is tested for the field", path, v.Kind())
	}
}

func TestDecodeRefusesAFileThatDoesNotFit(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	data := savedAt(t, p, events, len(events))
	if _, _, err := DecodeState(data, savedVersion); err != nil {
		t.Fatalf("a good file is refused: %v", err)
	}

	flipped := bytes.Clone(data)
	flipped[len(flipped)/2] ^= 0xff
	if _, _, err := DecodeState(flipped, savedVersion); !errors.Is(err, ErrSavedChecksum) {
		t.Errorf("a changed byte: err = %v, want ErrSavedChecksum", err)
	}
	if _, _, err := DecodeState(data, "v-other"); !errors.Is(err, ErrSavedVersion) {
		t.Errorf("another version: err = %v, want ErrSavedVersion", err)
	}
	for _, n := range []int{0, 5, len(savedMagic) + 10, len(data) / 2, len(data) - 1} {
		if _, _, err := DecodeState(data[:n], savedVersion); err == nil {
			t.Errorf("a file cut to %d bytes of %d is accepted", n, len(data))
		}
	}
	if _, _, err := DecodeState(data[:10], savedVersion); !errors.Is(err, ErrSavedCut) {
		t.Errorf("a file that cannot hold a checksum: err = %v, want ErrSavedCut", err)
	}

	sum := sha256.Sum256([]byte("a file with a right checksum and no content that we know"))
	foreign := append([]byte("a file with a right checksum and no content that we know"), sum[:]...)
	if _, _, err := DecodeState(foreign, savedVersion); !errors.Is(err, ErrSavedFormat) {
		t.Errorf("a foreign file with a right checksum: err = %v, want ErrSavedFormat", err)
	}
}

func TestDiffStatesNamesTheFirstTaskAndFieldThatDiffer(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	a, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	if err := DiffStates(a, a); err != nil {
		t.Fatalf("a state differs from itself: %v", err)
	}
	b, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	if err := DiffStates(a, b); err != nil {
		t.Fatalf("two folds of one log differ: %v", err)
	}

	cases := []struct {
		name        string
		change      func(*State)
		task, field string
	}{
		{"an exported field", func(s *State) { s.Tasks["T-2"].Title = "other" }, "T-2", "Title"},
		{"an unexported field of a session", func(s *State) { s.Tasks["T-1"].Sessions[0].recordedSpawnStatus = "x" }, "T-1", "Sessions[0].recordedSpawnStatus"},
		{"an unexported field of the task", func(s *State) { s.Tasks["T-1"].recordedWorkflow = "x" }, "T-1", "recordedWorkflow"},
		{"a field of the hook state of a task", func(s *State) { s.Tasks["T-1"].hooks.byKey[s.Tasks["T-1"].hooks.order[0]].pid++ }, "T-1", "hooks.byKey[{developer s-dev}].pid"},
		{"a field of the hook state of the project", func(s *State) {
			s.projectHooks.byKey[s.projectHooks.order[0]].inTurn = !s.projectHooks.byKey[s.projectHooks.order[0]].inTurn
		}, "", "projectHooks.byKey[{developer s-dev}].inTurn"},
		{"a time", func(s *State) { s.Tasks["T-1"].Since = s.Tasks["T-1"].Since.Add(time.Nanosecond) }, "T-1", "Since"},
		{"a pointer that is nil", func(s *State) { s.Tasks["T-9"].Priority = nil }, "T-9", "Priority"},
		{"the order", func(s *State) { s.Order[0], s.Order[1] = s.Order[1], s.Order[0] }, "", "Order"},
	}
	for _, c := range cases {
		changed, err := p.fold(events)
		if err != nil {
			t.Fatal(err)
		}
		c.change(changed)
		err = DiffStates(a, changed)
		var d *StateDifference
		if !errors.As(err, &d) {
			t.Errorf("%s: err = %v, want a *StateDifference", c.name, err)
			continue
		}
		if d.Task != c.task || d.Field != c.field {
			t.Errorf("%s: the difference is at %q %q, want %q %q", c.name, d.Task, d.Field, c.task, c.field)
		}
		if !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: the message %q does not name the field", c.name, err)
		}
	}

	same, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	same.events, same.Tasks["T-1"].events = nil, nil
	if err := DiffStates(a, same); err != nil {
		t.Errorf("the raw events are compared: %v", err)
	}
}

func TestATimeComparesEqualAfterTheRoundTrip(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	s, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	local := time.FixedZone("x", 3600)
	s.Tasks["T-1"].Since = time.Date(2026, 3, 4, 5, 6, 7, 8, local)
	data, err := EncodeState(s, SavedHeader{Version: savedVersion})
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := DecodeState(data, savedVersion)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Tasks["T-1"].Since.Equal(s.Tasks["T-1"].Since) {
		t.Fatalf("Since = %v, want %v", got.Tasks["T-1"].Since, s.Tasks["T-1"].Since)
	}
}

func TestAHookSessionDoesNotShareTheBackgroundWorkOfAnEvent(t *testing.T) {
	t.Parallel()
	_, events := savedFixture(t)
	var stopped eventlog.Event
	for _, e := range events {
		if e.ShortType() == TypeSessionStopped && e.Subject == "T-1" && e.ActorSession == "s-1" {
			stopped = e
		}
	}
	sessions := hookSessions(events)
	var work []harness.BackgroundWork
	for _, hs := range sessions {
		if hs.id == "s-1" {
			work = hs.background.Work
		}
	}
	if len(work) != 1 {
		t.Fatalf("work = %+v, want the one job of the stop event", work)
	}
	work[0].Text = "changed by a reader"
	var d SessionStopped
	if err := stopped.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if got := (*d.Background)[0].Text; got != "a job" {
		t.Fatalf("the data of the event now holds %q: the hook session shares its slice", got)
	}
}
