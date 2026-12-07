package board

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// agentSpawnProject makes a project from testdata/agent-spawn/profile.yaml:
// "in-progress" is owned by the developer agent type (instance: reuse,
// limit: 1), "review" by a human. It uses the same fakeHarness that
// spawn_test.go registers, so [Project.PlanSpawn] resolves a real harness
// without touching Claude Code.
func agentSpawnProject(t *testing.T) *Project {
	return newProject(t, "testdata/agent-spawn/profile.yaml")
}

func TestAgentSpawnActionStartsASessionAndRecordsIt(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.findCalled {
		t.Error("agent.spawn did not check for an existing session on an instance: reuse status")
	}
	if !b.startCalled {
		t.Error("agent.spawn did not start a session")
	}
	if b.startPlan.Cwd != p.workdirOrRoot() {
		t.Errorf("Start got Cwd = %q, want the project's own workdir (the task has none): %q", b.startPlan.Cwd, p.workdirOrRoot())
	}
	if b.startPlan.Agent != "developer" {
		t.Errorf("Start got Agent = %q, want developer", b.startPlan.Agent)
	}

	want := Session{Agent: "developer", Name: b.startPlan.SessionName, Backend: "fake", Ref: "workspace:1", PromptHash: b.startPlan.PromptHash, SpawnStatus: "in-progress", recordedSpawnStatus: "in-progress"}
	if len(moved.Sessions) != 1 || moved.Sessions[0] != want {
		t.Errorf("Sessions = %+v, want exactly %+v", moved.Sessions, want)
	}
	if b.startPlan.PromptHash == "" {
		t.Error("Start's own plan carries no PromptHash")
	}

	var sawAction, sawSpawned bool
	for _, e := range moved.events {
		switch e.ShortType() {
		case TypeActionRan:
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Action != "agent.spawn" {
				continue
			}
			sawAction = true
			if !d.Pass || d.Spawned != "started" || d.SpawnRef != "workspace:1" {
				t.Errorf("action.ran = %+v, want a passing, started result naming the reference", d)
			}
		case TypeSessionSpawned:
			sawSpawned = true
		}
	}
	if !sawAction {
		t.Error("no action.ran event for agent.spawn")
	}
	if !sawSpawned {
		t.Error("no session.spawned event")
	}
}

// TestAgentSpawnActionWithNoneBackendRecordsNotStarted is ACS-76's own
// acceptance criterion: with ACS_BACKEND=none (stood in for here by setting
// [Project.spawnBackend] to [NoneBackend] directly, the same way a real
// ACS_BACKEND=none would resolve through [DefaultBackend]), agent.spawn
// starts no real session, and its action.ran event says so in words, not
// only through the backend name a reader would have to already know the
// meaning of.
func TestAgentSpawnActionWithNoneBackendRecordsNotStarted(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	p.spawnBackend = NewNoneBackend()
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Sessions) != 1 || moved.Sessions[0].Backend != NoneBackendName {
		t.Errorf("Sessions = %+v, want one recorded session on backend %q", moved.Sessions, NoneBackendName)
	}

	var sawAction, sawSpawned bool
	for _, e := range moved.events {
		switch e.ShortType() {
		case TypeActionRan:
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Action != "agent.spawn" {
				continue
			}
			sawAction = true
			if !d.Pass || d.Spawned != "not started (ACS_BACKEND=none)" || d.SpawnRef == "" {
				t.Errorf("action.ran = %+v, want a passing, not-started result naming the reference", d)
			}
		case TypeSessionSpawned:
			sawSpawned = true
		}
	}
	if !sawAction {
		t.Error("no action.ran event for agent.spawn")
	}
	if !sawSpawned {
		t.Error("no session.spawned event")
	}
}

// TestAgentSpawnActionFindsAnExistingSessionAndStartsNothing proves the
// second check, for a session a human started by hand: the developer's
// first session ends (a session.ended hook), so the log no longer shows a
// live one, and only then does agent.spawn fall back to asking the backend
// to find one by title.
func TestAgentSpawnActionFindsAnExistingSessionAndStartsNothing(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	closeLoggedSession(t, p, task.ID)

	b.findCalled, b.startCalled = false, false
	b.findFound, b.findRef = true, "workspace:1"

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.findCalled {
		t.Error("agent.spawn did not look for the existing session")
	}
	if b.startCalled {
		t.Error("agent.spawn started a new session although Find found one")
	}
	if len(moved.Sessions) != 1 {
		t.Errorf("Sessions = %+v, want still exactly one: finding a session records no new one", moved.Sessions)
	}

	// moved.Events holds the task's whole history, including the first
	// move's own "started" action.ran; the last agent.spawn event is this
	// move's.
	var last *ActionRan
	for _, e := range moved.events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action == "agent.spawn" {
			last = &d
		}
	}
	if last == nil {
		t.Fatal("no action.ran event for agent.spawn")
	}
	if !last.Pass || last.Spawned != "found" || last.SpawnRef != "workspace:1" {
		t.Errorf("action.ran = %+v, want a passing, found result naming the reference", last)
	}
	// ACS-140: fakeBackend has no Waker, the same as a plain terminal, so
	// agent.spawn cannot wake it and records why, without failing the move.
	if last.WakeError == "" {
		t.Error("action.ran carries no WakeError for a backend with no Waker")
	}
}

// fakeWakeBackend is a [fakeBackend] that also implements [Waker], for the
// tests below that need a backend agent.spawn's own reused-session path
// (ACS-140) can actually wake.
type fakeWakeBackend struct {
	fakeBackend
	wakeCalled         bool
	wakeRef, wakeTitle string
	wakeMessage        string
	wakeErr            error

	// onWake, when set, runs inside Wake: a test scripts the woken session's
	// turn-started hook here.
	onWake func(message string)
}

func (f *fakeWakeBackend) Wake(_ context.Context, ref string, place Place, message string) error {
	f.wakeCalled, f.wakeRef, f.wakeTitle, f.wakeMessage = true, ref, place.Legacy, message
	if f.onWake != nil {
		f.onWake(message)
	}
	return f.wakeErr
}

// fakeNudgeBackend adds the [WakeNudger] second net to [fakeWakeBackend].
// unsent is what its fake screen shows; onNudge runs when Nudge submits.
type fakeNudgeBackend struct {
	fakeWakeBackend
	unsent  bool
	nudges  int
	onNudge func(message string)
}

func (f *fakeNudgeBackend) Nudge(_ context.Context, _ string, _ Place, message string) (bool, error) {
	if !f.unsent {
		return false, nil
	}
	f.nudges++
	if f.onNudge != nil {
		f.onNudge(message)
	}
	return true, nil
}

// spawnedResult moves task from review back to in-progress against a
// found session and returns agent.spawn's action.ran.
func spawnedResult(t *testing.T, p *Project, b interface{ setFound() }, task *Task) ActionRan {
	t.Helper()
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	closeLoggedSession(t, p, task.ID)
	b.setFound()
	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	var last *ActionRan
	for _, e := range moved.events {
		var d ActionRan
		if e.ShortType() == TypeActionRan && e.DecodeData(&d) == nil && d.Action == "agent.spawn" {
			last = &d
		}
	}
	if last == nil {
		t.Fatal("no action.ran event for agent.spawn")
	}
	return *last
}

func (f *fakeBackend) setFound() { f.findFound, f.findRef = true, "workspace:1" }

// promptHook records the prompt hook of the developer's session for the
// wake pointer message.
func promptHook(t *testing.T, p *Project, task, message string) {
	t.Helper()
	if err := p.RecordHook(developer, task, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: message}); err != nil {
		t.Error(err)
	}
}

// TestWakeIsConfirmedByTurnStart is ACS-150's acceptance criterion 1: the
// three outcomes of the confirmation, with a fake backend and a scripted log.
func TestWakeIsConfirmedByTurnStart(t *testing.T) {
	t.Parallel()
	t.Run("turn started within the bound", func(t *testing.T) {
		p := agentSpawnProject(t)
		task := mustCreate(t, p, "work")
		b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}}
		b.onWake = func(m string) { promptHook(t, p, task.ID, m) }
		p.spawnBackend = b
		got := spawnedResult(t, p, &b.fakeBackend, task)
		if got.Spawned != "found and woken" || got.WakeError != "" || b.nudges != 0 {
			t.Errorf("got %+v, nudges %d, want found and woken with no nudge", got, b.nudges)
		}
	})
	t.Run("unsent on screen: one Enter, then confirmed", func(t *testing.T) {
		p := agentSpawnProject(t)
		task := mustCreate(t, p, "work")
		b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}, unsent: true}
		b.onNudge = func(m string) { promptHook(t, p, task.ID, m) }
		p.wakeConfirmTimeout = 300 * time.Millisecond
		p.spawnBackend = b
		got := spawnedResult(t, p, &b.fakeBackend, task)
		if got.Spawned != "found and woken" || got.WakeError != "" || b.nudges != 1 {
			t.Errorf("got %+v, nudges %d, want found and woken after one nudge", got, b.nudges)
		}
	})
	t.Run("unsent on screen: Enter does not help", func(t *testing.T) {
		p := agentSpawnProject(t)
		task := mustCreate(t, p, "work")
		b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}, unsent: true}
		p.wakeConfirmTimeout = 300 * time.Millisecond
		p.spawnBackend = b
		got := spawnedResult(t, p, &b.fakeBackend, task)
		if got.Spawned != "found" || !strings.Contains(got.WakeError, "wake not confirmed") || b.nudges != 1 {
			t.Errorf("got %+v, nudges %d, want found, a WakeError and exactly one nudge", got, b.nudges)
		}
	})
	t.Run("nothing on screen, nothing in the log", func(t *testing.T) {
		p := agentSpawnProject(t)
		task := mustCreate(t, p, "work")
		b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}}
		p.wakeConfirmTimeout = 300 * time.Millisecond
		p.spawnBackend = b
		got := spawnedResult(t, p, &b.fakeBackend, task)
		if got.Spawned != "found" || !strings.Contains(got.WakeError, "wake not confirmed") || b.nudges != 0 {
			t.Errorf("got %+v, nudges %d, want found and a WakeError with no nudge", got, b.nudges)
		}
	})
	t.Run("a turn with another text does not confirm", func(t *testing.T) {
		p := agentSpawnProject(t)
		task := mustCreate(t, p, "work")
		b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}
		b.onWake = func(string) { promptHook(t, p, task.ID, "something else") }
		p.wakeConfirmTimeout = 300 * time.Millisecond
		p.spawnBackend = b
		got := spawnedResult(t, p, &b.fakeBackend, task)
		if got.Spawned != "found" || got.WakeError == "" {
			t.Errorf("got %+v, want found with a WakeError", got)
		}
	})
}

// TestAgentSpawnActionWakesAFoundSession is ACS-140's own acceptance
// criterion: agent.spawn, finding a session already running, delivers a
// fixed pointer to it through the backend's own [Waker], and its action.ran
// says "found and woken" naming the reference.
func TestAgentSpawnActionWakesAFoundSession(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	b.onWake = func(m string) { promptHook(t, p, task.ID, m) }

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	closeLoggedSession(t, p, task.ID)
	b.findFound, b.findRef = true, "workspace:1"

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.wakeCalled {
		t.Fatal("agent.spawn did not deliver a wake to the found session")
	}
	if b.wakeRef != "workspace:1" || b.wakeTitle != sessionTitle(task.ID, "developer") {
		t.Errorf("Wake got ref=%q title=%q, want workspace:1 and the developer's own session title", b.wakeRef, b.wakeTitle)
	}
	want := task.ID + " is now in-progress: read acs show " + task.ID
	if b.wakeMessage != want {
		t.Errorf("Wake message = %q, want %q", b.wakeMessage, want)
	}

	var last *ActionRan
	for _, e := range moved.events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action == "agent.spawn" {
			last = &d
		}
	}
	if last == nil {
		t.Fatal("no action.ran event for agent.spawn")
	}
	if !last.Pass || last.Spawned != "found and woken" || last.SpawnRef != "workspace:1" || last.WakeError != "" {
		t.Errorf("action.ran = %+v, want a passing 'found and woken' result with no WakeError", last)
	}
}

// TestAgentSpawnActionRecordsAFailedWake proves the other half: a delivery
// failure is recorded on WakeError, Spawned stays "found" (unwoken), and the
// move still passes — the whole point of ACS-140's own "does not fail the
// move" acceptance criterion.
func TestAgentSpawnActionRecordsAFailedWake(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}
	b.wakeErr = errors.New("cmux is not running")
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	closeLoggedSession(t, p, task.ID)
	b.findFound, b.findRef = true, "workspace:1"

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatalf("a failed wake must not fail the move: %v", err)
	}

	var last *ActionRan
	for _, e := range moved.events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action == "agent.spawn" {
			last = &d
		}
	}
	if last == nil {
		t.Fatal("no action.ran event for agent.spawn")
	}
	if !last.Pass || last.Spawned != "found" || last.SpawnRef != "workspace:1" {
		t.Errorf("action.ran = %+v, want a passing, found (unwoken) result", last)
	}
	if !strings.Contains(last.WakeError, "cmux is not running") {
		t.Errorf("WakeError = %q, want it to name the delivery's own error", last.WakeError)
	}
}

// TestAgentSpawnActionWithNoneBackendReusedRecordsNotWoken is ACS-140's own
// acceptance criterion for [NoneBackend]: it never has a real session behind
// a found reference, so agent.spawn does not even attempt a delivery, and
// says so in words. Unlike the other reused-session tests here, this one
// records no session.ended hook: [NoneBackend.Find] always reports no
// match, so the reused case it wants must come from the log alone, the
// first-shot session agent.spawn's own first move already started, still
// live when the task comes back around to in-progress.
func TestAgentSpawnActionWithNoneBackendReusedRecordsNotWoken(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	p.spawnBackend = NewNoneBackend()
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}

	var last *ActionRan
	for _, e := range moved.events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action == "agent.spawn" {
			last = &d
		}
	}
	if last == nil {
		t.Fatal("no action.ran event for agent.spawn")
	}
	if !last.Pass || last.Spawned != "found, not woken (ACS_BACKEND=none)" || last.SpawnRef == "" || last.WakeError != "" {
		t.Errorf("action.ran = %+v, want a passing, not-woken result with no WakeError", last)
	}
}

func TestAgentSpawnActionDoesNothingForAHumanOwnedStatus(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "review"})
	if err != nil {
		t.Fatal(err)
	}
	if b.findCalled || b.startCalled {
		t.Error("agent.spawn must do nothing when the target status is owned by a human")
	}
	if len(moved.Sessions) != 0 {
		t.Errorf("Sessions = %+v, want none", moved.Sessions)
	}

	var found bool
	for _, e := range moved.events {
		if e.ShortType() == TypeSessionSpawned {
			t.Error("no session.spawned event must be recorded")
		}
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action != "agent.spawn" {
			continue
		}
		found = true
		if !d.Pass || d.Spawned != "" || d.SpawnRef != "" {
			t.Errorf("action.ran = %+v, want a passing no-op", d)
		}
	}
	if !found {
		t.Error("no action.ran event for agent.spawn")
	}
}

// TestAgentSpawnActionDoesNothingForAProjectScopeOwnedStatus moves a task
// into "new", owned by coordinator, a project-scope agent type: agent.spawn
// must pass and start nothing, the same as it does for a human-owned
// status, so that a move can never start a second coordinator.
func TestAgentSpawnActionDoesNothingForAProjectScopeOwnedStatus(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "review")

	b.findCalled, b.startCalled = false, false
	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if b.findCalled || b.startCalled {
		t.Error("agent.spawn must do nothing when the target status is owned by a project-scope agent type")
	}
	if len(moved.Sessions) != 0 {
		t.Errorf("Sessions = %+v, want none", moved.Sessions)
	}

	var found bool
	for _, e := range moved.events {
		if e.ShortType() == TypeSessionSpawned {
			t.Error("no session.spawned event must be recorded")
		}
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action != "agent.spawn" {
			continue
		}
		found = true
		if !d.Pass || d.Spawned != "" || d.SpawnRef != "" {
			t.Errorf("action.ran = %+v, want a passing no-op", d)
		}
	}
	if !found {
		t.Error("no action.ran event for agent.spawn")
	}
}

func TestAgentSpawnActionSkipsWhenWipLimitRefusesTheMove(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	t1 := mustCreate(t, p, "one")
	t2 := mustCreate(t, p, "two")

	mustMove(t, p, coordinator, t1.ID, "in-progress")
	b.findCalled, b.startCalled = false, false

	_, err := p.MoveTask(coordinator, Move{ID: t2.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "at its limit") {
		t.Fatalf("err = %v, want a refusal naming developer's limit", err)
	}
	if b.findCalled || b.startCalled {
		t.Error("agent.spawn must not run before the wip limit refuses the move")
	}
}

// agentSpawnGitProfileYAML pairs branch.create and worktree.create with
// agent.spawn on the same transition, so a test can check that agent.spawn,
// last in the list, sees the workdir that worktree.create made earlier in
// it, before any move event exists to fold it onto the task the usual way.
// "rollout" is owned by deployer, a cwd: root agent type, reached from
// "started" while the task still carries the workdir "started" made: a
// test can then prove that cwd: root ignores it.
const agentSpawnGitProfileYAML = `
profile: agent-spawn-git
harness: fake-harness
agents:
  developer: {model: ""}
  deployer:  {model: "", cwd: root}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:     {category: todo,   owner: coordinator}
      started: {category: active, owner: developer, instance: new}
      rollout: {category: active, owner: deployer,  instance: new}
    transitions:
      - {from: new, to: started, restrict: [coordinator, human], actions: [branch.create, worktree.create, agent.spawn]}
      - {from: started, to: rollout, restrict: [developer, human], actions: [agent.spawn]}
`

// agentSpawnGitProject is [actionProject], with a profile that also spawns
// the developer's session at the end of the same action list.
func agentSpawnGitProject(t *testing.T) (p *Project, repo string) {
	t.Helper()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	repo = filepath.Join(base, "repo")
	git(t, base, "init", "-q", "--bare", "-b", "main", remote)
	git(t, base, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "f")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "push", "-q", "origin", "main")

	profileDir := t.TempDir()
	path := filepath.Join(profileDir, "profile.yaml")
	if err := os.WriteFile(path, []byte(agentSpawnGitProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(profileDir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileDir, "agents", "deployer.md"), []byte("deployer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err = Init(t.TempDir(), Config{
		Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true,
		Workdir: repo, Worktrees: filepath.Join(base, "worktrees"),
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p, repo
}

func TestAgentSpawnActionUsesTheWorkdirWorktreeCreateMadeInTheSameList(t *testing.T) {
	t.Parallel()
	p, _ := agentSpawnGitProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.startCalled {
		t.Fatal("agent.spawn did not start a session")
	}
	if moved.Workdir == "" {
		t.Fatal("worktree.create did not set Workdir")
	}
	if b.startPlan.Cwd != moved.Workdir {
		t.Errorf("Start got Cwd = %q, want the workdir worktree.create made in the same list: %q", b.startPlan.Cwd, moved.Workdir)
	}
}

// TestAgentSpawnActionCwdRootIgnoresTheTaskWorkdir is the ACS-56 regression:
// a task moving from "started" (developer, cwd: task) into "rollout"
// (deployer, cwd: root) already carries the workdir "started" made. A
// deployer must reach the project root, where the board and the profile
// are, not that leftover code worktree.
func TestAgentSpawnActionCwdRootIgnoresTheTaskWorkdir(t *testing.T) {
	t.Parallel()
	p, _ := agentSpawnGitProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir == "" || moved.Workdir == p.Root {
		t.Fatalf("want a task workdir distinct from the project root %q, got %q", p.Root, moved.Workdir)
	}

	b.startCalled = false
	moved, err = p.MoveTask(developer, Move{ID: task.ID, To: "rollout"})
	if err != nil {
		t.Fatal(err)
	}
	if !b.startCalled {
		t.Fatal("agent.spawn did not start a session")
	}
	if b.startPlan.Cwd != p.Root {
		t.Errorf("Start got Cwd = %q, want the project root %q: cwd: root must win although the task has a workdir", b.startPlan.Cwd, p.Root)
	}
	if moved.Workdir == "" {
		t.Error("the task's own workdir must stay recorded; cwd: root only changes where the session starts")
	}
}

// TestSpawnCwdExplicitOverridesEitherMode proves that an explicit cwd (acs
// spawn --cwd) wins over both an agent type's own cwd: task and its cwd:
// root.
func TestSpawnCwdExplicitOverridesEitherMode(t *testing.T) {
	t.Parallel()
	p, _ := agentSpawnGitProject(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	task := mustCreate(t, p, "work")
	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}

	explicit := t.TempDir()
	if got, err := p.SpawnCwd(moved, "started", explicit); err != nil || got != explicit {
		t.Errorf("cwd: task with an explicit cwd = %q, %v, want %q, nil", got, err, explicit)
	}
	if got, err := p.SpawnCwd(moved, "rollout", explicit); err != nil || got != explicit {
		t.Errorf("cwd: root with an explicit cwd = %q, %v, want %q, nil", got, err, explicit)
	}
}

// closeThenSpawnTask makes a task in in-review with a live session of each
// agent type, on a project whose send-back runs agents.close and then
// agent.spawn.
func closeThenSpawnTask(t *testing.T) (*Project, *fakeBackend, *Task) {
	t.Helper()
	p := newProject(t, "testdata/close-spawn/profile.yaml")
	fb := &fakeBackend{name: "fake", startRef: "ref-new", closeResult: CloseClosed}
	p.spawnBackend = fb
	p.backendByName = func(string) (Backend, error) { return fb, nil }
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")
	recordTestSession(t, p, task.ID, "reviewer", "n-rev", "fake", "ref-rev")
	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err = st.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p, fb, task
}

// spawnMoveEvents returns the types of the session.* events of moved, in
// order, and the action.ran of agent.spawn.
func spawnMoveEvents(t *testing.T, moved *Task, since int) (types []string, spawn ActionRan) {
	t.Helper()
	for _, e := range moved.events[since:] {
		switch e.ShortType() {
		case TypeSessionClosed, TypeSessionSpawned:
			types = append(types, e.ShortType())
		case TypeActionRan:
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Action == "agent.spawn" {
				spawn = d
			}
		}
	}
	return types, spawn
}

func TestAgentSpawnAfterAgentsCloseStartsANewSession(t *testing.T) {
	t.Parallel()
	p, fb, task := closeThenSpawnTask(t)
	before := len(task.events)

	moved, err := p.MoveTask(Actor{Name: "reviewer", Session: "sess-rev"}, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	types, spawn := spawnMoveEvents(t, moved, before)
	if !spawn.Pass || spawn.Spawned != "started" || spawn.SpawnRef != "ref-new" {
		t.Errorf("agent.spawn action.ran = %+v, want a passing, started result for ref-new", spawn)
	}
	if !fb.startCalled {
		t.Error("agent.spawn did not start a session")
	}
	if got := strings.Join(types, ","); got != "session.spawned,session.closed" {
		t.Errorf("session events = %s, want session.spawned then session.closed: agent.spawn records its session during the action, the move records the closes after", got)
	}
	open := 0
	for _, s := range moved.Sessions {
		if s.Agent == "developer" && !s.Closed {
			open++
			if s.Ref != "ref-new" {
				t.Errorf("open developer session = %+v, want ref-new", s)
			}
		}
	}
	if open != 1 {
		t.Errorf("open developer sessions = %d, want 1", open)
	}
}

func TestAgentSpawnAfterAgentsCloseStillFindsTheCallersOwnSession(t *testing.T) {
	t.Parallel()
	p, fb, task := closeThenSpawnTask(t)
	before := len(task.events)

	moved, err := p.MoveTask(Actor{Name: "developer", Session: "sess-dev"}, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	_, spawn := spawnMoveEvents(t, moved, before)
	if !spawn.Pass || spawn.Spawned == "started" {
		t.Errorf("agent.spawn action.ran = %+v, want the caller's own session found, not started", spawn)
	}
	if fb.startCalled {
		t.Error("agent.spawn started a session although the caller's own was alive")
	}
}
