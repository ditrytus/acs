package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

	want := Session{Agent: "developer", Name: b.startPlan.SessionName, Backend: "fake", Ref: "workspace:1", PromptHash: b.startPlan.PromptHash}
	if len(moved.Sessions) != 1 || moved.Sessions[0] != want {
		t.Errorf("Sessions = %+v, want exactly %+v", moved.Sessions, want)
	}
	if b.startPlan.PromptHash == "" {
		t.Error("Start's own plan carries no PromptHash")
	}

	var sawAction, sawSpawned bool
	for _, e := range moved.Events {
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
	for _, e := range moved.Events {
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
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	if err := p.RecordHook(developer, task.ID, harness.HookSessionEnd, harness.HookData{SessionID: "s-1"}); err != nil {
		t.Fatal(err)
	}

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
	for _, e := range moved.Events {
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
}

// TestAgentSpawnActionRecordsAFoundSessionUnderANewReference is ACS-104's
// own acceptance criterion for agent.spawn: unlike
// [TestAgentSpawnActionFindsAnExistingSessionAndStartsNothing], where Find
// answers with the very reference the log already had, here it answers
// with a different one — a backend that restarted, for example, can
// renumber every session it runs. agent.spawn records that reference, and
// its own action.ran names the old one too (SpawnPrevRef), so a human or
// the coordinator reading the task's history sees the whole story, not
// just the newest fact.
func TestAgentSpawnActionRecordsAFoundSessionUnderANewReference(t *testing.T) {
	p := agentSpawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	if err := p.RecordHook(developer, task.ID, harness.HookSessionEnd, harness.HookData{SessionID: "s-1"}); err != nil {
		t.Fatal(err)
	}

	b.findFound, b.findRef = true, "workspace:9"

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Sessions) != 1 || moved.Sessions[0].Ref != "workspace:9" {
		t.Errorf("Sessions = %+v, want exactly one, under the new reference", moved.Sessions)
	}

	var last *ActionRan
	for _, e := range moved.Events {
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
	if !last.Pass || last.Spawned != "found" || last.SpawnRef != "workspace:9" || last.SpawnPrevRef != "workspace:1" {
		t.Errorf("action.ran = %+v, want found workspace:9 (was workspace:1)", last)
	}
}

func TestAgentSpawnActionDoesNothingForAHumanOwnedStatus(t *testing.T) {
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
	for _, e := range moved.Events {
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
	for _, e := range moved.Events {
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
	gitEnv(t)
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
