package board

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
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
	item, err := p.OpenItem(developer, task.ID, task.ID, "assumption", map[string]string{"text": "the old port"}, false)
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
	at := time.Date(2026, 1, 1, 9, len(f.sessions), 0, 0, time.UTC)
	mustRawEvent(t, f.p, coordinator, at, TypeSessionSpawned, subject, SessionSpawned{Agent: agent, Name: "acs-test-" + subject + agent, Backend: "fake", Ref: ref})
	mustRawEvent(t, f.p, Actor{Name: agent}, at.Add(time.Second), TypeSessionStarted, subject, SessionStarted{SessionID: "s-" + agent + ref, PID: pid, PIDStarted: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)})
	f.p.Log.Now = func() time.Time { return at.Add(time.Minute) }
	f.sessions[ref] = [2]string{agent, subject}
	f.b.onWake = func(message string) {
		ref := f.b.wakeRef
		f.typed[ref] = append(f.typed[ref], message)
		s := f.sessions[ref]
		mustRawEvent(t, f.p, Actor{Name: s[0]}, time.Now().UTC(), TypeSessionTurnStarted, s[1], SessionTurnStarted{SessionID: "s-" + s[0] + ref, Text: message})
	}
}

func (f *deliveryFixture) pointer(say string) string {
	return f.task + ": assumption #" + strconv.Itoa(f.item) + " rejected: " + say + " Read acs show " + f.task
}

func (f *deliveryFixture) reject(t *testing.T) {
	t.Helper()
	if _, err := f.p.CloseItems(human, "", f.task, map[string]string{"assumption": "reject"}, []int{f.item}, "use the other port"); err != nil {
		t.Fatal(err)
	}
}

func (f *deliveryFixture) attempts(t *testing.T) []ItemDelivered {
	t.Helper()
	var out []ItemDelivered
	for _, e := range mustRead(t, f.p) {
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
	if want := restoredMessage + " " + f.pointer(sayArchitect); plan.ResumeSessionID != "s-developerworkspace:1" || plan.Message != want {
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
	var waking []bool
	for _, e := range mustRead(t, f.p) {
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

// A route with two entries for one dead session resumes it once: the second
// entry types into the session that the first one started.
func TestASecondEntryForTheSameSessionDoesNotStartItAgain(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.p.Profile.Items["assumption"].Outcomes["reject"] = profile.ItemOutcome{
		Restrict: profile.Actors{profile.ActorHuman},
		Route:    []profile.ItemRoute{{To: profile.ActorOpener, Say: "one"}, {To: profile.ActorOwner, Say: "two"}},
	}
	f.session(t, "developer", f.task, "workspace:1", 999)
	f.sessions["workspace:30"] = [2]string{"developer", f.task}
	// The resumed harness has a live process, as a real one does.
	f.b.onStart = func(plan SpawnPlan) {
		mustRawEvent(t, f.p, developer, f.p.Log.Now(), TypeSessionStarted, f.task, SessionStarted{SessionID: plan.ResumeSessionID, PID: 4242, PIDStarted: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)})
	}
	f.reject(t)
	if want := []string{"close:workspace:1", "start"}; !slices.Equal(f.b.calls, want) {
		t.Errorf("calls = %v, want %v", f.b.calls, want)
	}
	if got := f.typed["workspace:30"]; len(got) != 1 || !strings.Contains(got[0], "two") {
		t.Errorf("typed into the resumed window: %q, want the second pointer", got)
	}
}

// The session can come back between the command and the delivery, so the
// decision is made under the lock of the session.
func TestADeliveryDecidesAfterItHasTheLockOfTheSession(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 999)
	f.sessions["workspace:9"] = [2]string{"developer", f.task}
	// Two goroutines write events below, so the clock is one that both can
	// read, and nothing else of the fixture changes while they run.
	var minutes atomic.Int64
	f.p.Log.Now = func() time.Time { return time.Date(2026, 1, 1, 10, int(minutes.Add(1)), 0, 0, time.UTC) }
	comeBack := func() error {
		_, err := f.p.transact(func(*State) ([]eventlog.Event, error) {
			spawned, err := f.p.event(coordinator, TypeSessionSpawned, f.task, SessionSpawned{Agent: "developer", Name: "acs-test-back", Backend: "fake", Ref: "workspace:9"})
			if err != nil {
				return nil, err
			}
			started, err := f.p.event(developer, TypeSessionStarted, f.task, SessionStarted{SessionID: "s-developerworkspace:9", PID: 4242, PIDStarted: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)})
			return []eventlog.Event{spawned, started}, err
		})
		return err
	}
	held := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- withSpawnLock(f.p.Root, f.task, "developer", func() error {
			close(held)
			time.Sleep(200 * time.Millisecond)
			return comeBack()
		})
	}()
	<-held
	f.reject(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(f.b.calls) != 0 || len(f.typed["workspace:9"]) != 1 {
		t.Errorf("calls = %v, typed = %v, want the pointer typed into the session that came back", f.b.calls, f.typed)
	}
}

func TestAPointerWhoseTurnStartedLateIsNotTypedAgain(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 4242)
	typed := 0
	f.b.onWake = func(string) { typed++ }
	f.reject(t)
	mustRawEvent(t, f.p, developer, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), TypeSessionPromptQueued, f.task, SessionTurnStarted{SessionID: "s-developer", Text: f.pointer(sayArchitect)})
	f.p.runDeliveries(f.p.State)
	if got := f.attempts(t); typed != 1 || len(got) != 2 || got[1].Result != resultDelivered {
		t.Errorf("typed %d times, attempts = %+v", typed, got)
	}
}

func TestAFailedAttemptIsNoActivityOfTheTask(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	mustMove(t, f.p, developer, f.task, "review")
	f.reject(t)
	before := taskState(t, f.p, f.task).facts.lastSeq
	f.p.runDeliveries(f.p.State)
	if got := taskState(t, f.p, f.task).facts.lastSeq; got != before || len(f.attempts(t)) != 2 {
		t.Errorf("last activity = #%d, want #%d after %d attempts", got, before, len(f.attempts(t)))
	}
}

func TestAnAcknowledgementWithARouteDelivers(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.p.Profile.Items["assumption"].Outcomes["acknowledge"] = profile.ItemOutcome{
		Restrict: profile.Actors{profile.ActorHuman}, Route: []profile.ItemRoute{{To: profile.ActorOpener}},
	}
	f.session(t, "developer", f.task, "workspace:1", 4242)
	if _, err := f.p.CloseItems(human, "", f.task, map[string]string{"assumption": "acknowledge"}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if got := f.typed["workspace:1"]; len(got) != 1 {
		t.Errorf("typed = %q, want one pointer", got)
	}
}

func TestOnlyTheOwnerOfTheCurrentStatusIsStarted(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	if _, err := f.p.AskTask(developer, Ask{ID: f.task, Text: "Which port?"}); err != nil {
		t.Fatal(err)
	}
	f.session(t, "architect", "", "workspace:3", 4242)
	f.reject(t)
	if f.b.startCalled || len(f.typed["workspace:3"]) != 1 {
		t.Errorf("started = %v, typed = %v, want no start and the pointer to the architect", f.b.startCalled, f.typed)
	}
}

func TestABuildThatMayNotWriteSendsNothing(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:1", 4242)
	f.b.wakeErr = errors.New("surface not found")
	f.reject(t)
	f.b.wakeErr, f.b.wakeCalled = nil, false
	f.p.Config.Fixture = false
	if errs := f.p.runDeliveries(f.p.State); len(errs) != 1 || !errors.Is(errs[0], ErrLiveBoard) || f.b.wakeCalled {
		t.Errorf("errors = %v, typed = %v, want a refusal and nothing typed", errs, f.b.wakeCalled)
	}
}

// A block scalar of YAML ends with a line break, which is not part of the
// pointer.
func TestThePointerIsOneLine(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.p.Profile.Items["assumption"].Outcomes["reject"] = profile.ItemOutcome{
		Restrict: profile.Actors{profile.ActorHuman}, Done: "refused\n",
		Route: []profile.ItemRoute{{To: profile.ActorOpener, Say: "Read the note.\n"}},
	}
	f.session(t, "developer", f.task, "workspace:1", 4242)
	f.reject(t)
	want := f.task + ": assumption #" + strconv.Itoa(f.item) + " refused: Read the note. Read acs show " + f.task
	if got := f.typed["workspace:1"]; !slices.Equal(got, []string{want}) {
		t.Errorf("typed = %q, want %q", got, want)
	}
}
