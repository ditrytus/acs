package board

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// stalePromptProfileYAML is a small, self-contained profile for this
// file's own tests: a developer owns "in-progress" (instance: reuse, so
// one spawn stays the task's only session), with its own agent prose and
// a note on "in-progress" that a test can rewrite between checks.
const stalePromptProfileYAML = `
profile: stale-prompt-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer, instance: reuse}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: done, restrict: developer}
`

// writeText writes content to path, making its parent directories first.
func writeText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stalePromptFixture writes [stalePromptProfileYAML], the developer's own
// agent prose, and its note on "in-progress", into dir, and returns the
// profile's own path.
func stalePromptFixture(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, stalePromptProfileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v1\n")
	return path
}

// stalePromptProject makes a project from a fresh copy of
// [stalePromptFixture], in its own profile directory (separate from the
// project root, the same shape a real library profile has), so a test can
// mutate the profile directory's own files between checks.
func stalePromptProject(t *testing.T) (p *Project, profileDir string) {
	t.Helper()
	profileDir = t.TempDir()
	path := stalePromptFixture(t, profileDir)
	return newProject(t, path), profileDir
}

// spawnInProgress moves a fresh task to "in-progress" and spawns its
// developer session with a [fakeBackend], returning the resulting
// [SpawnResult]: res.Plan.Env has ACS_AGENT, ACS_TASK, ACS_PROMPT_HASH and
// ACS_PROMPT_FILE, exactly as a real launcher script would export them.
func spawnInProgress(t *testing.T, p *Project) SpawnResult {
	t.Helper()
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	res, err := p.Spawn(context.Background(), developer, b, tt, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// envFromPlan returns a getenv func reading plan's own Env map, standing
// in for the real environment a launcher script exports.
func envFromPlan(plan SpawnPlan) func(string) string {
	return func(key string) string { return plan.Env[key] }
}

// TestCheckStalePromptNoNoticeWhenNothingChanged proves that a freshly
// spawned session's own prompt, recomposed with nothing changed, is not
// stale.
func TestCheckStalePromptNoNoticeWhenNothingChanged(t *testing.T) {
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)

	notice := p.CheckStalePrompt(envFromPlan(res.Plan), time.Now())
	if notice.Stale || notice.Message != "" {
		t.Errorf("CheckStalePrompt = %+v, want nothing stale", notice)
	}
}

// TestCheckStalePromptNoticeAfterANoteFileChanges proves acceptance
// criterion 1: rewriting the (status, role) note a live session's prompt
// carries makes the next check notice it, with the command the message
// names.
func TestCheckStalePromptNoticeAfterANoteFileChanges(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatalf("CheckStalePrompt = %+v before any change, want current", n)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	notice := p.CheckStalePrompt(getenv, time.Now())
	if !notice.Stale {
		t.Fatal("CheckStalePrompt did not notice the note file changed")
	}
	if !strings.Contains(notice.Message, "acs prompt --diff") {
		t.Errorf("notice message = %q, want it to name acs prompt --diff", notice.Message)
	}
}

// TestCheckStalePromptNoticeAfterTheProfileChanges proves acceptance
// criterion 1's second case: a structural profile change — here, giving
// the developer agent type a limit, which changes its generated status
// entry's own owner line — is noticed too. A structural change needs a
// fresh profile parse, unlike a prose file (read at compose time), so this
// test reloads the project the way a new acs command would.
func TestCheckStalePromptNoticeAfterTheProfileChanges(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatalf("CheckStalePrompt = %+v before any change, want current", n)
	}

	writeText(t, filepath.Join(dir, "profile.yaml"), strings.Replace(
		stalePromptProfileYAML, "developer: {model: sonnet}", "developer: {model: sonnet, limit: 3}", 1))

	p2, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	notice := p2.CheckStalePrompt(getenv, time.Now())
	if !notice.Stale {
		t.Fatal("CheckStalePrompt did not notice the profile changed")
	}
}

// TestCheckStalePromptNoticeAfterTheEmbeddedRootChanges proves acceptance
// criterion 1's third case, with a fake root standing in for a binary
// upgrade: [profile.SetRootFS] swaps the built-in root's own filesystem,
// and the next check, with nothing else touched, notices its prose
// changed.
func TestCheckStalePromptNoticeAfterTheEmbeddedRootChanges(t *testing.T) {
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatalf("CheckStalePrompt = %+v before any change, want current", n)
	}

	restore := profile.SetRootFS(fstest.MapFS{
		"root/base/task-agent.md": &fstest.MapFile{Data: []byte("an upgraded root's own new sentence.\n")},
	})
	defer restore()

	notice := p.CheckStalePrompt(getenv, time.Now())
	if !notice.Stale {
		t.Fatal("CheckStalePrompt did not notice the embedded root changed")
	}
}

// TestCheckStalePromptThrottles proves acceptance criterion 1's 10-minute
// limit, with a fake clock instead of a real sleep: the notice fires once,
// stays quiet on an immediate second check although the prompt is still
// stale, and fires again once staleNoticeInterval has passed.
func TestCheckStalePromptThrottles(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	now := time.Now()
	first := p.CheckStalePrompt(getenv, now)
	if first.Message == "" {
		t.Fatal("the first check on a stale prompt must print the notice")
	}

	soon := p.CheckStalePrompt(getenv, now.Add(1*time.Minute))
	if !soon.Stale || soon.Message != "" {
		t.Errorf("a check within staleNoticeInterval = %+v, want Stale with no Message", soon)
	}

	later := p.CheckStalePrompt(getenv, now.Add(staleNoticeInterval))
	if later.Message == "" {
		t.Error("a check at or past staleNoticeInterval must print the notice again")
	}
}

// TestCheckStalePromptDoesNothingWithNoHash proves that a session with no
// ACS_PROMPT_HASH at all — started by hand, or by a version of acs before
// this feature — gets no notice: "nothing breaks".
func TestCheckStalePromptDoesNothingWithNoHash(t *testing.T) {
	p, _ := stalePromptProject(t)
	spawnInProgress(t, p)
	getenv := func(string) string { return "" }
	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale || n.Message != "" {
		t.Errorf("CheckStalePrompt with no env = %+v, want nothing", n)
	}
}

// TestPromptDiffNamesTheChangedStatusEntry proves acceptance criterion 2:
// after the (status, role) note changes, `acs prompt --diff`'s own output
// names the changed generated entry.
func TestPromptDiffNamesTheChangedStatusEntry(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if out, err := p.PromptDiff(getenv); err != nil || out != "" {
		t.Fatalf("PromptDiff before any change = %q, %v, want empty", out, err)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	out, err := p.PromptDiff(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "in-progress (delivery)") {
		t.Errorf("PromptDiff = %q, want it to name the in-progress (delivery) entry", out)
	}
	if !strings.Contains(out, "-note v1") || !strings.Contains(out, "+note v2, changed") {
		t.Errorf("PromptDiff = %q, want a unified diff of the note's own lines", out)
	}
	if strings.Contains(out, "developer prose") {
		t.Errorf("PromptDiff = %q, want only the changed part, not the unchanged \"what you are\" part", out)
	}
}

// TestPromptAckStopsTheNoticeAndWritesTheEvent proves acceptance criterion
// 2's second case: acknowledging a stale prompt records a
// session.prompt-acked event with the old and the new hash, and the next
// check reports the prompt current again.
func TestPromptAckStopsTheNoticeAndWritesTheEvent(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	if n := p.CheckStalePrompt(getenv, time.Now()); !n.Stale {
		t.Fatal("expected the prompt to be stale before the ack")
	}

	acked, err := p.PromptAck(developer, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !acked {
		t.Fatal("PromptAck reported nothing to acknowledge")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(res.Plan.Env["ACS_TASK"])
	if err != nil {
		t.Fatal(err)
	}
	var sawAck bool
	for _, e := range task.Events {
		if e.ShortType() == TypeSessionPromptAcked {
			var d SessionPromptAcked
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Agent != "developer" || d.OldHash == "" || d.NewHash == "" || d.OldHash == d.NewHash {
				t.Errorf("session.prompt-acked data = %+v, want distinct non-empty hashes", d)
			}
			sawAck = true
		}
	}
	if !sawAck {
		t.Error("PromptAck recorded no session.prompt-acked event")
	}

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Errorf("CheckStalePrompt after ack = %+v, want current", n)
	}
}

// TestPromptAckThenANewChangeGivesANewNotice proves acceptance criterion
// 2's third case: a second, later change gives a fresh notice, not the one
// the ack already silenced.
func TestPromptAckThenANewChangeGivesANewNotice(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	notePath := filepath.Join(dir, "notes", "in-progress", "developer.md")

	writeText(t, notePath, "note v2\n")
	if acked, err := p.PromptAck(developer, getenv); err != nil || !acked {
		t.Fatalf("PromptAck = %v, %v", acked, err)
	}
	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatal("expected current right after the ack")
	}

	writeText(t, notePath, "note v3\n")
	notice := p.CheckStalePrompt(getenv, time.Now())
	if !notice.Stale || notice.Message == "" {
		t.Errorf("CheckStalePrompt after a second change = %+v, want a fresh notice", notice)
	}
}

// TestPromptAckWithNothingChangedDoesNothing proves that acknowledging an
// already-current prompt writes no event: there is nothing to acknowledge.
func TestPromptAckWithNothingChangedDoesNothing(t *testing.T) {
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	acked, err := p.PromptAck(developer, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if acked {
		t.Error("PromptAck reported acknowledging a prompt that never changed")
	}
}

// TestTaskViewMarksAStaleSession proves acceptance criterion 3: `acs
// show`'s own structured view (and, through it, the text renderer) marks a
// live session's prompt as current, then stale, then acked.
func TestTaskViewMarksAStaleSession(t *testing.T) {
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	taskID := res.Plan.Env["ACS_TASK"]

	view := func() SessionView {
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		task, err := s.Task(taskID)
		if err != nil {
			t.Fatal(err)
		}
		v := p.TaskView(s, task, nil)
		if len(v.Sessions) != 1 {
			t.Fatalf("Sessions = %+v, want exactly one", v.Sessions)
		}
		return v.Sessions[0]
	}

	if sv := view(); sv.Prompt != PromptCurrent {
		t.Errorf("Prompt = %q before any change, want %q", sv.Prompt, PromptCurrent)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	sv := view()
	if sv.Prompt != PromptStale {
		t.Errorf("Prompt = %q after the note changed, want %q", sv.Prompt, PromptStale)
	}
	if sv.PromptSince == nil {
		t.Error("PromptSince is nil for a session with a recorded PromptHash")
	}

	if _, err := p.PromptAck(developer, getenv); err != nil {
		t.Fatal(err)
	}
	if sv := view(); sv.Prompt != PromptAcked {
		t.Errorf("Prompt = %q after the ack, want %q", sv.Prompt, PromptAcked)
	}
}

// sharedStatusProfileYAML has two workflows that share the status
// "rollout", which the same task-scope agent owns in both.
const sharedStatusProfileYAML = `
profile: shared-status-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
task_types: {feature: delivery, ops: operations}
workflows:
  delivery:
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: developer, instance: reuse}
      done:    {category: done,   final: true}
    transitions:
      - {from: new, to: rollout, restrict: coordinator}
      - {from: rollout, to: done, restrict: developer}
  operations:
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: developer, instance: reuse}
      done:    {category: done,   final: true}
    transitions:
      - {from: new, to: rollout, restrict: coordinator}
      - {from: rollout, to: done, restrict: developer}
`

// spawnInSharedStatus makes a project from [sharedStatusProfileYAML],
// moves a delivery task to "rollout" and spawns its developer session.
func spawnInSharedStatus(t *testing.T) (*Project, SpawnResult) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, sharedStatusProfileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	p := newProject(t, path)

	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "rollout")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	res, err := p.Spawn(context.Background(), developer, b, s.Tasks[task.ID], t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	return p, res
}

// TestCheckStalePromptNoNoticeInASharedStatus proves that a status two
// workflows share does not make a freshly spawned session stale.
func TestCheckStalePromptNoNoticeInASharedStatus(t *testing.T) {
	p, res := spawnInSharedStatus(t)

	notice := p.CheckStalePrompt(envFromPlan(res.Plan), time.Now())
	if notice.Stale || notice.Message != "" {
		t.Errorf("CheckStalePrompt = %+v, want nothing stale", notice)
	}
}

// TestTaskViewMarksASessionInASharedStatusCurrent proves that acs show
// reads the same session as current.
func TestTaskViewMarksASessionInASharedStatusCurrent(t *testing.T) {
	p, res := spawnInSharedStatus(t)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(res.Plan.Env["ACS_TASK"])
	if err != nil {
		t.Fatal(err)
	}

	v := p.TaskView(s, task, nil)
	if len(v.Sessions) != 1 || v.Sessions[0].Prompt != PromptCurrent {
		t.Errorf("Sessions = %+v, want one with Prompt %q", v.Sessions, PromptCurrent)
	}
}

// TestPromptDiffIsEmptyInASharedStatus proves that acs prompt --diff has
// nothing to show for a freshly spawned session.
func TestPromptDiffIsEmptyInASharedStatus(t *testing.T) {
	p, res := spawnInSharedStatus(t)

	diff, err := p.PromptDiff(envFromPlan(res.Plan))
	if err != nil {
		t.Fatal(err)
	}
	if diff != "" {
		t.Errorf("PromptDiff = %q, want empty", diff)
	}
}

// TestPromptAckDoesNothingInASharedStatus proves that acs prompt --ack has
// nothing to acknowledge for a freshly spawned session.
func TestPromptAckDoesNothingInASharedStatus(t *testing.T) {
	p, res := spawnInSharedStatus(t)

	acked, err := p.PromptAck(developer, envFromPlan(res.Plan))
	if err != nil {
		t.Fatal(err)
	}
	if acked {
		t.Error("PromptAck = true, want false: nothing changed")
	}
}

// movingOnProfileYAML has a developer status that a move with agent.spawn
// enters, a reviewer status after it, and an interrupt.
const movingOnProfileYAML = `
profile: moving-on-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
  reviewer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer, instance: reuse}
      in-review:         {category: active, owner: reviewer, instance: reuse}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator, actions: [agent.spawn]}
      - {from: in-progress, to: in-review, restrict: developer, actions: [agent.spawn]}
      - {from: in-review, to: done, restrict: coordinator}
`

// spawnByMove makes a project from [movingOnProfileYAML] and starts a task
// with the move that spawns its developer session, so that the log records
// the session before the move, as a real board does. It returns the task's
// ID, the session's environment and the profile's directory.
func spawnByMove(t *testing.T) (p *Project, id string, getenv func(string) string, dir string) {
	t.Helper()
	dir = t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, movingOnProfileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "agents", "reviewer.md"), "reviewer prose\n")
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v1\n")
	p = newProject(t, path)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b

	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := b.startPlan.Env
	return p, task.ID, func(key string) string { return env[key] }, dir
}

// wantCurrent fails t unless the session that getenv describes has no
// notice, no diff, nothing to acknowledge, and is marked current.
func wantCurrent(t *testing.T, p *Project, id string, getenv func(string) string) {
	t.Helper()
	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Errorf("CheckStalePrompt = %+v, want nothing stale", n)
	}
	diff, err := p.PromptDiff(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if diff != "" {
		t.Errorf("PromptDiff = %q, want empty", diff)
	}
	acked, err := p.PromptAck(developer, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if acked {
		t.Error("PromptAck = true, want false: nothing changed")
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range p.TaskView(s, task, nil).Sessions {
		if v.Agent == "developer" && v.Prompt != PromptCurrent {
			t.Errorf("developer session Prompt = %q, want %q", v.Prompt, PromptCurrent)
		}
	}
}

// TestSessionStaysCurrentWhenItsTaskMovesToAnotherRole proves that a
// developer session is not stale once its task waits for a reviewer.
func TestSessionStaysCurrentWhenItsTaskMovesToAnotherRole(t *testing.T) {
	p, id, getenv, _ := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")

	wantCurrent(t, p, id, getenv)
}

// TestSessionStaysCurrentThroughAnInterrupt proves the same for a task that
// waits on a question and then returns.
func TestSessionStaysCurrentThroughAnInterrupt(t *testing.T) {
	p, id, getenv, _ := spawnByMove(t)
	mustAsk(t, p, developer, id, "which colour?")
	wantCurrent(t, p, id, getenv)

	if _, err := p.AnswerTask(human, id, "blue"); err != nil {
		t.Fatal(err)
	}
	wantCurrent(t, p, id, getenv)
}

// TestSpawnStatusProseChangeReachesASessionWhileItsTaskIsAway proves that
// the comparison still covers the status the session was spawned into.
func TestSpawnStatusProseChangeReachesASessionWhileItsTaskIsAway(t *testing.T) {
	p, id, getenv, dir := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	if n := p.CheckStalePrompt(getenv, time.Now()); !n.Stale {
		t.Fatal("CheckStalePrompt did not notice the note of the spawn status changed")
	}
	diff, err := p.PromptDiff(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "note v2, changed") {
		t.Errorf("PromptDiff = %q, want the changed note", diff)
	}
	acked, err := p.PromptAck(developer, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !acked {
		t.Error("PromptAck = false, want true")
	}
}

// TestResumedSessionKeepsTheStatusItWasSpawnedInto proves that a session
// that acs up resumes while its task is with another role gets the prompt of
// its own status, and stays current.
func TestResumedSessionKeepsTheStatusItWasSpawnedInto(t *testing.T) {
	p, id, getenv, _ := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}

	plan, err := p.planTaskSession(task, "developer", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.PromptHash != getenv("ACS_PROMPT_HASH") {
		t.Errorf("resumed prompt = %q, want the prompt of the spawn", plan.PromptText)
	}
	if err := p.recordSessionSpawned(developer, id, plan, SpawnResult{Backend: "fake", Ref: "workspace:9", Resumed: true}); err != nil {
		t.Fatal(err)
	}

	wantCurrent(t, p, id, envFromPlan(plan))
}
