package board

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// A deliveryFixture is a task in development with an assumption of its
// developer, on a board that also has an architect, and a backend that records
// what is typed into which window.
type deliveryFixture struct {
	p     *Project
	b     *fakeWakeBackend
	task  string
	item  int
	typed map[string][]string // by window reference
	// sessions maps a window reference to the agent and the subject of the
	// session in it.
	sessions map[string][2]string
}

const sayArchitect = "The human rejected this default. Read the note."

func newDeliveryFixture(t *testing.T) *deliveryFixture {
	t.Helper()
	p := personal(t)
	p.Profile.Agents["architect"] = profile.Agent{Scope: profile.ScopeProject, Model: "sonnet"}
	procStart := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: procStart})
	task := spawnableTask(t, p, "in-progress")
	item, err := p.OpenItem(developer, task.ID, task.ID, "assumption", map[string]string{"text": "the old port"})
	if err != nil {
		t.Fatal(err)
	}
	f := &deliveryFixture{p: p, task: task.ID, item: item, typed: map[string][]string{}, sessions: map[string][2]string{}}
	f.b = &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}}
	p.spawnBackend = f.b
	p.wakeConfirmTimeout = 50 * time.Millisecond
	return f
}

// session records a session of agent on subject ("" for the project) in the
// window ref, alive when pid is 4242.
func (f *deliveryFixture) session(t *testing.T, agent, subject, ref string, pid int) {
	t.Helper()
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	mustRawEvent(t, f.p, coordinator, at, TypeSessionSpawned, subject, SessionSpawned{Agent: agent, Name: "acs-test-" + subject + agent, Backend: "fake", Ref: ref})
	mustRawEvent(t, f.p, Actor{Name: agent}, at.Add(time.Second), TypeSessionStarted, subject, SessionStarted{SessionID: "s-" + agent, PID: pid, PIDStarted: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)})
	f.p.Log.Now = func() time.Time { return at.Add(time.Minute) }
	f.sessions[ref] = [2]string{agent, subject}
	f.b.onWake = func(message string) {
		ref := f.b.wakeRef
		f.typed[ref] = append(f.typed[ref], message)
		s := f.sessions[ref]
		mustRawEvent(t, f.p, Actor{Name: s[0]}, time.Now().UTC(), TypeSessionTurnStarted, s[1], SessionTurnStarted{SessionID: "s-" + s[0], Text: message})
	}
}

func (f *deliveryFixture) pointer(say string) string {
	return f.task + ": assumption #" + strconv.Itoa(f.item) + " rejected: " + say + " Read acs show " + f.task
}

func (f *deliveryFixture) reject(t *testing.T) {
	t.Helper()
	if err := f.p.RejectAssumption(human, f.task, f.item, "use the other port"); err != nil {
		t.Fatal(err)
	}
}

func (f *deliveryFixture) attempts(t *testing.T) []ItemDelivered {
	t.Helper()
	events, err := f.p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []ItemDelivered
	for _, e := range events {
		if e.ShortType() != TypeItemDelivered {
			continue
		}
		var d ItemDelivered
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func (f *deliveryFixture) owed(t *testing.T) []Undelivered {
	t.Helper()
	return f.p.Undelivered(taskState(t, f.p, f.task))
}

func TestAPointerIsTypedIntoTheLiveSessionOfTheOpener(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 4242)
	f.session(t, "coordinator", "", "workspace:2", 4242)
	f.reject(t)
	if got, want := f.typed["workspace:1"], []string{f.pointer(sayArchitect)}; !slices.Equal(got, want) {
		t.Errorf("typed into the developer's window: %q, want %q", got, want)
	}
	if len(f.typed["workspace:2"]) != 0 {
		t.Errorf("typed into the coordinator's window: %q", f.typed["workspace:2"])
	}
	want := []ItemDelivered{{Item: f.item, To: profile.ActorOpener, Role: "developer", Session: "workspace:1", Result: resultDelivered}}
	if got := f.attempts(t); !slices.Equal(got, want) {
		t.Errorf("attempts = %+v, want %+v", got, want)
	}
	if got := f.owed(t); len(got) != 0 {
		t.Errorf("undelivered = %+v", got)
	}
}

func TestADeadSessionOfTheRecipientIsResumedWithThePointer(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 999)
	f.b.onStart = reportSessionStart(t, f.p, developer, f.task)
	f.reject(t)
	plan := f.b.startPlan
	if want := restoredMessage + " " + f.pointer(sayArchitect); plan.ResumeSessionID != "s-developer" || plan.Message != want {
		t.Errorf("plan = resume %q with %q, want s-developer with %q", plan.ResumeSessionID, plan.Message, want)
	}
	if got := f.attempts(t); len(got) != 1 || got[0].Result != resultDelivered || got[0].Session != "workspace:30" {
		t.Errorf("attempts = %+v", got)
	}
}

func TestTheOwnerOfTheStatusWithNoSessionIsStarted(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.reject(t)
	if f.b.startPlan.Agent != "developer" || !strings.HasSuffix(f.b.startPlan.Message, " "+f.pointer(sayArchitect)) {
		t.Errorf("started %q with %q, want the developer with the pointer", f.b.startPlan.Agent, f.b.startPlan.Message)
	}
}

func TestARoleWithNoSessionUsesElse(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	mustMove(t, f.p, developer, f.task, "review")
	f.session(t, "architect", "", "workspace:3", 4242)
	f.reject(t)
	if got, want := f.typed["workspace:3"], []string{f.pointer(sayArchitect)}; !slices.Equal(got, want) {
		t.Errorf("typed into the architect's window: %q, want %q", got, want)
	}
}

func TestARouteWithNoElseFallsToTheCoordinator(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	mustMove(t, f.p, developer, f.task, "review")
	f.p.Profile.Items["assumption"].Outcomes["reject"] = profile.ItemOutcome{
		Restrict: profile.Actors{profile.ActorHuman},
		Route:    []profile.ItemRoute{{To: "developer"}},
	}
	f.session(t, "coordinator", "", "workspace:2", 4242)
	f.reject(t)
	want := f.task + ": assumption #" + strconv.Itoa(f.item) + " reject: read acs show " + f.task
	if got := f.typed["workspace:2"]; !slices.Equal(got, []string{want}) {
		t.Errorf("typed into the coordinator's window: %q, want %q", got, want)
	}
}

func TestAFailedDeliveryWakesTheWaitOnceAndThePassRepeatsIt(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 4242)
	f.b.wakeErr = errors.New("surface not found")
	onWake := f.b.onWake
	f.b.onWake = nil
	f.reject(t)
	if got := f.owed(t); len(got) != 1 || got[0].To != "developer" || got[0].Why != "surface not found" {
		t.Fatalf("undelivered = %+v", got)
	}
	f.p.runDeliveries(f.p.State)

	s, err := f.p.State()
	if err != nil {
		t.Fatal(err)
	}
	events, err := f.p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var waking []bool
	for _, e := range events {
		if e.ShortType() != TypeItemDelivered {
			continue
		}
		wakes, err := f.p.classifyEvent(s, e, "coordinator")
		if err != nil {
			t.Fatal(err)
		}
		waking = append(waking, wakes)
	}
	if !slices.Equal(waking, []bool{true, false}) {
		t.Errorf("waking = %v, want the first failure only", waking)
	}

	f.b.wakeErr, f.b.onWake = nil, onWake
	f.p.runDeliveries(f.p.State)
	f.p.runDeliveries(f.p.State)
	attempts := f.attempts(t)
	if len(attempts) != 3 || attempts[2].Result != resultDelivered {
		t.Errorf("attempts = %+v, want two failures and one delivery", attempts)
	}
	if got := f.owed(t); len(got) != 0 {
		t.Errorf("undelivered = %+v", got)
	}
}

func TestAProjectRoleWithNoSessionIsNotDeliveredAndAFinalTaskIsNotRetried(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	mustMove(t, f.p, developer, f.task, "review")
	f.reject(t)
	if got := f.owed(t); len(got) != 1 || got[0].To != "architect" || got[0].Why != "the project has no live session of the architect" {
		t.Fatalf("undelivered = %+v", got)
	}
	if _, err := f.p.MoveTask(Actor{Name: profile.ActorSystem}, Move{ID: f.task, To: "done", Transition: "accept-on-merge", On: "pr-merged"}); err != nil {
		t.Fatal(err)
	}
	f.p.runDeliveries(f.p.State)
	if got := f.attempts(t); len(got) != 1 {
		t.Errorf("attempts = %+v, want none after the task is final", got)
	}
}
