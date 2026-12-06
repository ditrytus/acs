package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// An upBackend is a [fakeBackend] that also wakes, and that reports the hook
// events that a real session sends when it comes up or gets a message.
type upBackend struct {
	fakeBackend
	p         *Project
	failTitle string
	starts    []string // the title of each start, in order
	wakes     []string // "title: message" of each wake, in order
	closes    []string // the ref of each close, in order
	noTurn    bool     // a woken session starts no turn
	n         int
}

func newUpBackend(p *Project) *upBackend {
	return &upBackend{fakeBackend: fakeBackend{name: "fake", closeResult: CloseClosed}, p: p}
}

func (u *upBackend) Start(_ context.Context, plan SpawnPlan) (StartResult, error) {
	if plan.Place.Legacy == u.failTitle {
		return StartResult{}, errors.New("cmux is gone")
	}
	u.starts = append(u.starts, plan.Place.Legacy)
	u.startPlans = append(u.startPlans, plan)
	if plan.Agent != DashboardAgent && plan.Agent != OtelAgent {
		u.sessionUp(plan.Agent, plan.Env["ACS_TASK"], plan.ResumeSessionID, plan.Message)
	}
	u.n++
	return StartResult{Ref: fmt.Sprintf("workspace:%d", 100+u.n)}, nil
}

func (u *upBackend) Close(_ context.Context, ref string, _ Place) (string, error) {
	u.closes = append(u.closes, ref)
	return CloseClosed, nil
}

func (u *upBackend) Wake(_ context.Context, _ string, place Place, message string) error {
	title := place.Legacy
	u.wakes = append(u.wakes, title+": "+message)
	if u.noTurn {
		return nil
	}
	agent, task := u.agentOf(title)
	u.turn(agent, task, "s-"+agent+task, message)
	return nil
}

// agentOf splits a session title into the agent type and the task ID.
func (u *upBackend) agentOf(title string) (agent, task string) {
	first, last, _ := strings.Cut(title, " ")
	if first == u.p.Config.Name {
		return last, ""
	}
	return last, first
}

func (u *upBackend) sessionUp(agent, task, resumeID, message string) {
	id := resumeID
	if id == "" {
		id = "fresh-" + agent + task
	}
	pid := int(upPID.Add(1))
	registerProcess(u.p, pid, reviveBase)
	u.p.getenv = func(k string) string {
		if k == HarnessPIDEnv {
			return strconv.Itoa(pid)
		}
		return ""
	}
	a := Actor{Name: agent, Session: id}
	if err := u.p.RecordHook(a, task, harness.HookSessionStart, harness.HookData{SessionID: id}); err != nil {
		panic(err)
	}
	if message != "" {
		u.turn(agent, task, id, message)
	}
}

func (u *upBackend) turn(agent, task, id, message string) {
	a := Actor{Name: agent, Session: id}
	if err := u.p.RecordHook(a, task, harness.HookTurnStart, harness.HookData{SessionID: id, Prompt: message}); err != nil {
		panic(err)
	}
}

func upProject(t *testing.T) *Project {
	p := newProject(t, "testdata/up/profile.yaml")
	p.wakeConfirmTimeout = 50 * time.Millisecond
	p.processStartTimeFunc = fakeProcessTable(nil)
	return p
}

// registerProcess makes pid a running process, started at started, in the
// process table of p.
func registerProcess(p *Project, pid int, started time.Time) {
	prev := p.processStartTimeFunc
	p.processStartTimeFunc = func(q int) (time.Time, bool, error) {
		if q == pid {
			return started, true, nil
		}
		return prev(q)
	}
}

// upPID numbers the harness processes that seedSession records.
var upPID atomic.Int64

func init() { upPID.Store(4000) }

// seedSession records a session of agent on task ("" for the project) as a
// restart leaves it: a spawn, a start with harness process pid and, when
// turned is true, a first turn. The process is alive in p's process table
// when alive is true.
func seedSession(t *testing.T, p *Project, agent, task string, alive, turned bool) {
	t.Helper()
	pid := int(upPID.Add(1))
	procStart := reviveBase.Add(-time.Hour)
	if alive {
		registerProcess(p, pid, procStart)
	}

	title := p.projectSessionTitle(agent)
	if task != "" {
		title = sessionTitle(task, agent)
	}
	mustRawEvent(t, p, human, reviveBase, TypeSessionSpawned, task, SessionSpawned{Agent: agent, Name: "acs-test-" + agent + task, Backend: "fake", Ref: "workspace:" + title})
	actor := Actor{Name: agent, Session: "s-" + agent + task}
	mustRawEvent(t, p, actor, reviveBase.Add(time.Second), TypeSessionStarted, task, SessionStarted{SessionID: actor.Session, PID: pid, PIDStarted: procStart})
	if turned {
		mustRawEvent(t, p, actor, reviveBase.Add(2*time.Second), TypeSessionTurnStarted, task, SessionTurnStarted{SessionID: actor.Session, Text: "go"})
	}
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
}

func upLines(t *testing.T, p *Project, b Backend, opts UpOptions) []string {
	t.Helper()
	lines, err := p.Up(context.Background(), human, b, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range lines {
		out = append(out, l.String())
	}
	return out
}

func logLen(t *testing.T, p *Project) int {
	t.Helper()
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return len(events)
}

// upFixture is a project with a coordinator, an architect, a task in
// in-progress and a task in review, each with a developer, and a done task
// with a developer; every session is dead, with its harness session ID.
func upFixture(t *testing.T) (*Project, *upBackend) {
	p := upProject(t)
	t1 := mustCreate(t, p, "in progress")
	t2 := mustCreate(t, p, "in review")
	t3 := mustCreate(t, p, "done")
	for _, id := range []string{t1.ID, t2.ID, t3.ID} {
		mustMove(t, p, coordinator, id, "in-progress")
	}
	mustMove(t, p, developer, t2.ID, "review")
	mustMove(t, p, developer, t3.ID, "review")
	mustMove(t, p, human, t3.ID, "done")

	for _, task := range []string{t1.ID, t2.ID, t3.ID} {
		seedSession(t, p, "developer", task, false, true)
	}
	seedSession(t, p, "architect", "", false, true)
	seedSession(t, p, "coordinator", "", false, true)
	return p, newUpBackend(p)
}

func TestUpAllResumesEverySessionAndWakesOnlyThoseWithWork(t *testing.T) {
	t.Parallel()
	p, b := upFixture(t)
	got := upLines(t, p, b, UpOptions{All: true})
	want := []string{
		"T-1 developer: resumed (its harness process is gone)",
		"T-2 developer: resumed (its harness process is gone)",
		"architect: resumed (its harness process is gone)",
		"coordinator: resumed (its harness process is gone)",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	wantStarts := []string{"T-1 developer", "T-2 developer", "test architect", "test coordinator"}
	if !slices.Equal(b.starts, wantStarts) {
		t.Errorf("starts = %q, want %q: tasks by priority, the coordinator last, the done task untouched", b.starts, wantStarts)
	}
	messages := map[string]string{}
	for _, plan := range b.startPlans {
		messages[plan.Place.Legacy] = plan.Message
		if plan.ResumeSessionID == "" {
			t.Errorf("%s was not resumed", plan.Place.Legacy)
		}
	}
	if m := messages["T-1 developer"]; !strings.HasPrefix(m, restoredMessage) || !strings.Contains(m, "T-1 is now in-progress") {
		t.Errorf("the in-progress developer got %q, want the restored pointer", m)
	}
	if m := messages["T-2 developer"]; m != "" {
		t.Errorf("the developer in review got %q, want no message", m)
	}
	if m := messages["test architect"]; m != "" {
		t.Errorf("the architect got %q, want no message", m)
	}
	if m := messages["test coordinator"]; m != projectRestoreMessage {
		t.Errorf("the coordinator got %q, want %q", m, projectRestoreMessage)
	}
}

func TestUpLeavesOutTheSessionOfARoleThatDoesNotOwnTheTask(t *testing.T) {
	t.Parallel()
	p, b := upFixture(t)

	got := upLines(t, p, b, UpOptions{})
	if want := "T-2 developer: skipped: comes back when the task moves to it"; got[1] != want {
		t.Fatalf("lines = %q, want the second %q", got, want)
	}
	if want := []string{"T-1 developer", "test architect", "test coordinator"}; !slices.Equal(b.starts, want) {
		t.Errorf("starts = %q, want %q", b.starts, want)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task("T-2")
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViews(t, p, task)
	if len(views) != 1 || views[0].State != "ended" || !views[0].Gone() {
		t.Errorf("views = %+v, want one session that ended as gone", views)
	}
	if d := p.decide(task.events, "developer"); d.Kind != sessionDead || d.SessionID != "s-developerT-2" {
		t.Errorf("decision = %+v, want a dead session that the next move resumes", d)
	}
}

func TestUpInAnInterruptStatusBringsBackTheOwnerOfTheReturnStatus(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "asks")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: task.ID, Text: "which?"}); err != nil {
		t.Fatal(err)
	}
	seedSession(t, p, "developer", task.ID, false, true)
	b := newUpBackend(p)

	got := upLines(t, p, b, UpOptions{})
	if want := "T-1 developer: resumed (its harness process is gone)"; got[0] != want {
		t.Fatalf("lines = %q, want first %q", got, want)
	}
	if m := b.startPlans[0].Message; m != "" {
		t.Errorf("message = %q, want none: the task waits for its answer", m)
	}
}

func TestUpASecondRunLeavesEverythingAlone(t *testing.T) {
	t.Parallel()
	p, b := upFixture(t)
	upLines(t, p, b, UpOptions{})
	starts, closes, n := len(b.starts), len(b.closes), logLen(t, p)

	got := upLines(t, p, b, UpOptions{})
	for i, l := range got {
		want := ": " + UpAlive
		if i == 1 {
			want = ": " + UpSkipped + upLeftOut
		}
		if !strings.Contains(l, want) {
			t.Errorf("line %q, want %q", l, want)
		}
	}
	if len(got) != 4 {
		t.Errorf("lines = %q, want 4", got)
	}
	if len(b.starts) != starts || len(b.closes) != closes || len(b.wakes) != 0 {
		t.Errorf("starts %d→%d, closes %d→%d, wakes %q: a second run must touch nothing", starts, len(b.starts), closes, len(b.closes), b.wakes)
	}
	if logLen(t, p) != n {
		t.Error("a second run wrote events")
	}
}

func TestUpWakesALiveSessionWithWorkThatStartedNoTurn(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	t1 := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, t1.ID, "in-progress")
	t2 := mustCreate(t, p, "more work")
	mustMove(t, p, coordinator, t2.ID, "in-progress")
	seedSession(t, p, "developer", t1.ID, true, false) // resumed by the backend, nobody woke it
	seedSession(t, p, "developer", t2.ID, true, true)  // has started a turn
	seedSession(t, p, "coordinator", "", true, true)
	b := newUpBackend(p)

	got := upLines(t, p, b, UpOptions{})
	for i, l := range got {
		got[i] = regexp.MustCompile(`\(process \d+\)`).ReplaceAllString(l, "(process N)")
	}
	want := []string{"T-1 developer: woken", "T-2 developer: alive (process N)", "coordinator: alive (process N)"}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	if len(b.wakes) != 1 || !strings.HasPrefix(b.wakes[0], "T-1 developer: "+restoredMessage) {
		t.Errorf("wakes = %q, want the restored pointer typed once into T-1 developer", b.wakes)
	}
	if len(b.starts) != 0 {
		t.Errorf("starts = %q, want none", b.starts)
	}

	if again := upLines(t, p, b, UpOptions{}); !strings.HasPrefix(again[0], "T-1 developer: alive (process ") || len(b.wakes) != 1 {
		t.Errorf("a second run: %q, wakes %q; the woken session has started a turn", again, b.wakes)
	}
}

func TestUpFailsAWakeThatNoTurnConfirms(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	seedSession(t, p, "developer", task.ID, true, false)
	b := newUpBackend(p)
	b.noTurn = true

	lines, err := p.Up(context.Background(), human, b, UpOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !lines[0].Failed || !strings.Contains(lines[0].Outcome, "wake not confirmed") {
		t.Errorf("line = %+v, want a failed wake", lines[0])
	}
}

func TestUpOnAProjectWithNoSessionStartsTheCoordinatorFresh(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	b := newUpBackend(p)

	got := upLines(t, p, b, UpOptions{})
	if want := []string{"coordinator: started fresh: it has no session on the log"}; !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	if want := []string{"test coordinator"}; !slices.Equal(b.starts, want) {
		t.Errorf("starts = %q, want %q", b.starts, want)
	}
	if m := b.startPlans[0].Message; m != startMessage || b.startPlans[0].ResumeSessionID != "" {
		t.Errorf("plan = %+v, want a fresh start with %q", b.startPlans[0], startMessage)
	}
}

func TestUpSkipsADeadSessionWithNoIDAndNoWork(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	seedSession(t, p, "coordinator", "", true, true)
	mustRawEvent(t, p, human, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-developer", Backend: "fake", Ref: "workspace:7"})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Hour) }
	b := newUpBackend(p)

	got := upLines(t, p, b, UpOptions{})
	if len(got) != 2 || !strings.HasPrefix(got[0], "T-1 developer: "+UpSkipped) {
		t.Fatalf("lines = %q, want the developer skipped", got)
	}
	if len(b.starts) != 0 || len(b.closes) != 0 {
		t.Errorf("starts %q, closes %q, want none", b.starts, b.closes)
	}
}

func TestUpOneFailureDoesNotStopTheRest(t *testing.T) {
	t.Parallel()
	p, b := upFixture(t)
	b.failTitle = "T-1 developer"

	lines, err := p.Up(context.Background(), human, b, UpOptions{All: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var failed []string
	for _, l := range lines {
		if l.Failed {
			failed = append(failed, l.String())
		}
	}
	if len(failed) != 1 || !strings.HasPrefix(failed[0], "T-1 developer: "+UpFailed) || !strings.Contains(failed[0], "cmux is gone") {
		t.Errorf("failed = %q, want only T-1 developer", failed)
	}
	if want := []string{"T-2 developer", "test architect", "test coordinator"}; !slices.Equal(b.starts, want) {
		t.Errorf("starts = %q, want %q: the others still come up", b.starts, want)
	}
}

func TestUpDryRunChangesNothing(t *testing.T) {
	t.Parallel()
	p, b := upFixture(t)
	n := logLen(t, p)

	got := upLines(t, p, b, UpOptions{DryRun: true, Dashboard: &UpDashboard{Port: 7000, Alive: func(context.Context) bool { return false }}})
	want := []string{
		"T-1 developer: resumed (its harness process is gone)",
		"T-2 developer: skipped: comes back when the task moves to it",
		"architect: resumed (its harness process is gone)",
		"coordinator: resumed (its harness process is gone)",
		"dashboard: started fresh: it does not answer on port 7000",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	if len(b.starts) != 0 || len(b.closes) != 0 || len(b.wakes) != 0 || logLen(t, p) != n {
		t.Errorf("starts %q, closes %q, wakes %q, events %d→%d: a dry run changes nothing", b.starts, b.closes, b.wakes, n, logLen(t, p))
	}
}

func TestUpDashboard(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	seedSession(t, p, "coordinator", "", true, true)
	b := newUpBackend(p)
	answers := false
	opts := UpOptions{Dashboard: &UpDashboard{Command: "/bin/acs", Port: 7000, Alive: func(context.Context) bool { return answers }}}

	got := upLines(t, p, b, opts)
	if want := "dashboard: started fresh: it does not answer on port 7000"; got[len(got)-1] != want {
		t.Fatalf("lines = %q, want last %q", got, want)
	}
	if want := []string{"test dashboard"}; !slices.Equal(b.starts, want) {
		t.Fatalf("starts = %q, want %q", b.starts, want)
	}
	plan := b.startPlans[0]
	if plan.Cwd != p.Root || plan.Agent != DashboardAgent {
		t.Errorf("plan = %+v, want the dashboard in the project root", plan)
	}

	answers = true
	got = upLines(t, p, b, opts)
	if want := "dashboard: alive"; got[len(got)-1] != want {
		t.Errorf("lines = %q, want last %q", got, want)
	}
	if len(b.starts) != 1 {
		t.Errorf("starts = %q: a dashboard that answers is not started again", b.starts)
	}
}

func TestUpOtel(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	seedSession(t, p, "coordinator", "", true, true)
	b := newUpBackend(p)
	var procs []harness.Process
	p.processTableFunc = func() ([]harness.Process, error) { return procs, nil }
	last := func(opts UpOptions) string {
		got := upLines(t, p, b, opts)
		return got[len(got)-1]
	}

	if got, want := last(UpOptions{Otel: &UpOtel{Command: "/bin/acs"}}), "otel: skipped: not configured"; got != want {
		t.Errorf("without an endpoint: %q, want %q", got, want)
	}
	if len(b.starts) != 0 {
		t.Fatalf("starts = %q: an exporter with no endpoint is not started", b.starts)
	}

	opts := UpOptions{Otel: &UpOtel{Command: "/bin/acs", Configured: true, Env: []string{"OTEL_EXPORTER_OTLP_HEADERS=x=a b"}}}
	if got, want := last(UpOptions{DryRun: true, Otel: opts.Otel}), "otel: would start"; got != want {
		t.Errorf("dry run: %q, want %q", got, want)
	}
	if len(b.starts) != 0 {
		t.Fatalf("starts = %q: a dry run starts nothing", b.starts)
	}
	if got, want := last(opts), "otel: started"; got != want {
		t.Fatalf("configured: %q, want %q", got, want)
	}
	plan := b.startPlans[len(b.startPlans)-1]
	if plan.Agent != OtelAgent || plan.Cwd != p.Root {
		t.Errorf("plan = %+v, want the otel tab in the project root", plan)
	}
	script, err := os.ReadFile(plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"export OTEL_EXPORTER_OTLP_HEADERS='x=a b'\n", "exec '/bin/acs' -C '" + p.Root + "' otel\n"} {
		if !strings.Contains(string(script), want) {
			t.Errorf("launcher script lacks %q:\n%s", want, script)
		}
	}
	if info, err := os.Stat(plan.ScriptFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("launcher script mode = %v (%v), want 0600: it holds the headers", info.Mode().Perm(), err)
	}

	procs = []harness.Process{{PID: 9, Args: "/bin/acs -C " + p.Root + " otel"}}
	if got, want := last(opts), "otel: alive"; got != want {
		t.Errorf("running: %q, want %q", got, want)
	}
	if err := p.WriteOtelPID(77); err != nil {
		t.Fatal(err)
	}
	procs = []harness.Process{{PID: 77, Args: "/bin/acs otel"}}
	if got, want := last(opts), "otel: alive"; got != want {
		t.Errorf("an exporter started by hand, with no -C, is found by its recorded pid: %q, want %q", got, want)
	}
	procs = []harness.Process{{PID: 77, Args: "/bin/vim otel.go"}}
	if got, want := last(opts), "otel: started"; got != want {
		t.Errorf("a recorded pid that another program reuses does not count: %q, want %q", got, want)
	}

	starts := len(b.starts)
	procs = []harness.Process{{PID: 9, Args: "/bin/acs -C " + p.Root + " otel --once"}, {PID: 10, Args: "/bin/acs -C /elsewhere otel"}}
	if got, want := last(opts), "otel: started"; got != want {
		t.Errorf("another project's exporter, and a run of --once, do not count: %q, want %q", got, want)
	}
	if len(b.starts) != starts+1 {
		t.Errorf("starts = %q: only the dead exporter is started", b.starts)
	}
}

func TestUpIsForAHumanOnly(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	if _, err := p.Up(context.Background(), coordinator, newUpBackend(p), UpOptions{}, nil); err == nil {
		t.Fatal("an agent must not run acs up")
	}
}

func TestUpLooksUpASessionWithNoRecordedProcessByName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		table []harness.Process
		want  string
	}{
		{"no process runs for it", nil, "T-1 developer: resumed (no process ran for it)"},
		{"its name runs", []harness.Process{{PID: 9, Args: "claude --name acs-test-developerT-1"}}, "T-1 developer: alive (found by name)"},
		{"only another session's name runs", []harness.Process{{PID: 9, Args: "claude --name acs-test-developerT-10"}}, "T-1 developer: resumed (no process ran for it)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := upProject(t)
			task := mustCreate(t, p, "in progress")
			mustMove(t, p, coordinator, task.ID, "in-progress")
			mustRawEvent(t, p, human, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-developer" + task.ID, Backend: "fake", Ref: "workspace:1"})
			actor := Actor{Name: "developer", Session: "s-old"}
			mustRawEvent(t, p, actor, reviveBase.Add(time.Second), TypeSessionStarted, task.ID, SessionStarted{SessionID: actor.Session})
			mustRawEvent(t, p, actor, reviveBase.Add(2*time.Second), TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: actor.Session, Text: "go"})
			p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
			p.processTableFunc = func() ([]harness.Process, error) { return c.table, nil }
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})

			lines := upLines(t, p, newUpBackend(p), UpOptions{DryRun: true})
			if len(lines) < 1 || lines[0] != c.want {
				t.Errorf("lines = %q, want first %q", lines, c.want)
			}
		})
	}
}
