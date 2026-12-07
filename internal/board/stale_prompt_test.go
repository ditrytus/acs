package board

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ditrytus/acs/internal/harness"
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

// nextCommand stands for a new `acs` command on the same project: a command
// is one process, so it reads the prose again.
func nextCommand(p *Project) { p.ResetPromptCache() }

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
	t.Parallel()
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
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatalf("CheckStalePrompt = %+v before any change, want current", n)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)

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
	t.Parallel()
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
	// Not parallel: it swaps the root file system of the profile package.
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
	nextCommand(p)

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
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)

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
	t.Parallel()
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
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)

	if out, err := p.PromptDiff(getenv); err != nil || out != "" {
		t.Fatalf("PromptDiff before any change = %q, %v, want empty", out, err)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)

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
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)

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
	for _, e := range task.events {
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
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	getenv := envFromPlan(res.Plan)
	notePath := filepath.Join(dir, "notes", "in-progress", "developer.md")

	writeText(t, notePath, "note v2\n")
	nextCommand(p)
	if acked, err := p.PromptAck(developer, getenv); err != nil || !acked {
		t.Fatalf("PromptAck = %v, %v", acked, err)
	}
	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Fatal("expected current right after the ack")
	}

	writeText(t, notePath, "note v3\n")
	nextCommand(p)
	notice := p.CheckStalePrompt(getenv, time.Now())
	if !notice.Stale || notice.Message == "" {
		t.Errorf("CheckStalePrompt after a second change = %+v, want a fresh notice", notice)
	}
}

// TestPromptAckWithNothingChangedDoesNothing proves that acknowledging an
// already-current prompt writes no event: there is nothing to acknowledge.
func TestPromptAckWithNothingChangedDoesNothing(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
		v := unwrap(p.TaskView(s, task, nil))
		if len(v.Sessions) != 1 {
			t.Fatalf("Sessions = %+v, want exactly one", v.Sessions)
		}
		return v.Sessions[0]
	}

	if sv := view(); sv.Prompt != PromptCurrent {
		t.Errorf("Prompt = %q before any change, want %q", sv.Prompt, PromptCurrent)
	}

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)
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
	t.Parallel()
	p, res := spawnInSharedStatus(t)

	notice := p.CheckStalePrompt(envFromPlan(res.Plan), time.Now())
	if notice.Stale || notice.Message != "" {
		t.Errorf("CheckStalePrompt = %+v, want nothing stale", notice)
	}
}

// TestTaskViewMarksASessionInASharedStatusCurrent proves that acs show
// reads the same session as current.
func TestTaskViewMarksASessionInASharedStatusCurrent(t *testing.T) {
	t.Parallel()
	p, res := spawnInSharedStatus(t)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(res.Plan.Env["ACS_TASK"])
	if err != nil {
		t.Fatal(err)
	}

	v := unwrap(p.TaskView(s, task, nil))
	if len(v.Sessions) != 1 || v.Sessions[0].Prompt != PromptCurrent {
		t.Errorf("Sessions = %+v, want one with Prompt %q", v.Sessions, PromptCurrent)
	}
}

// TestPromptDiffIsEmptyInASharedStatus proves that acs prompt --diff has
// nothing to show for a freshly spawned session.
func TestPromptDiffIsEmptyInASharedStatus(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
      rework:            {category: active, owner: developer, instance: reuse}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator, actions: [agent.spawn]}
      - {from: in-progress, to: in-review, restrict: developer, actions: [agent.spawn]}
      - {from: in-review, to: rework, restrict: coordinator, actions: [agent.spawn]}
      - {from: rework, to: in-review, restrict: developer, actions: [agent.spawn]}
      - {from: in-review, to: done, restrict: coordinator}
`

// movingOnProject makes a project from profileYAML, with the prose of its
// developer and reviewer, and returns the profile's directory.
func movingOnProject(t *testing.T, profileYAML string) (*Project, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, profileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "agents", "reviewer.md"), "reviewer prose\n")
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v1\n")
	writeText(t, filepath.Join(dir, "notes", "rework", "developer.md"), "rework note\n")
	return newProject(t, path), dir
}

// spawnByMove makes a project from [movingOnProfileYAML] and starts a task
// with the move that spawns its developer session, so that the log records
// the session before the move, as a real board does. It returns the task's
// ID, the session's environment and the profile's directory.
func spawnByMove(t *testing.T) (p *Project, id string, getenv func(string) string, dir string) {
	t.Helper()
	p, dir = movingOnProject(t, movingOnProfileYAML)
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
	for _, v := range unwrap(p.TaskView(s, task, nil)).Sessions {
		if v.Agent == "developer" && v.Prompt != PromptCurrent {
			t.Errorf("developer session Prompt = %q, want %q", v.Prompt, PromptCurrent)
		}
	}
}

// TestSessionStaysCurrentWhenItsTaskMovesToAnotherRole proves that a
// developer session is not stale once its task waits for a reviewer.
func TestSessionStaysCurrentWhenItsTaskMovesToAnotherRole(t *testing.T) {
	t.Parallel()
	p, id, getenv, _ := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")

	wantCurrent(t, p, id, getenv)
}

// TestSessionStaysCurrentThroughAnInterrupt proves the same for a task that
// waits on a question and then returns.
func TestSessionStaysCurrentThroughAnInterrupt(t *testing.T) {
	t.Parallel()
	p, id, getenv, _ := spawnByMove(t)
	mustAsk(t, p, developer, id, "which colour?")
	wantCurrent(t, p, id, getenv)

	if _, err := p.AnswerTask(human, Answer{ID: id, Text: "blue"}); err != nil {
		t.Fatal(err)
	}
	wantCurrent(t, p, id, getenv)
}

// TestSpawnStatusProseChangeReachesASessionWhileItsTaskIsAway proves that
// the comparison still covers the status the session was spawned into.
func TestSpawnStatusProseChangeReachesASessionWhileItsTaskIsAway(t *testing.T) {
	t.Parallel()
	p, id, getenv, dir := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")

	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")
	nextCommand(p)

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
	t.Parallel()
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
	if err := p.recordSessionSpawned(developer, id, plan, SpawnResult{Backend: "fake", Ref: "workspace:9", Resumed: true, SessionID: "h1"}); err != nil {
		t.Fatal(err)
	}

	wantCurrent(t, p, id, envFromPlan(plan))
}

// sessionPrompt returns the prompt state that acs show gives each session of
// agent on the task id, in order.
func sessionPrompt(t *testing.T, p *Project, id, agent string) []string {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range unwrap(p.TaskView(s, task, nil)).Sessions {
		if v.Agent == agent {
			out = append(out, v.Prompt)
		}
	}
	return out
}

// TestSessionThatARetriedMoveFindsStaysCurrent proves that a session whose
// move was refused after its spawn takes the status of the move that then
// found it.
func TestSessionThatARetriedMoveFindsStaysCurrent(t *testing.T) {
	t.Parallel()
	p, _ := movingOnProject(t, movingOnProfileYAML)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	// A refused move records the session that its agent.spawn started, and
	// nothing else.
	target := *task
	target.Status = "in-progress"
	res, err := p.Spawn(context.Background(), coordinator, b, &target, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	b.findFound, b.findRef = true, "workspace:1"
	mustMove(t, p, coordinator, task.ID, "in-progress")
	b.findFound, b.startRef = false, "workspace:2"
	mustMove(t, p, developer, task.ID, "in-review")

	wantCurrent(t, p, task.ID, envFromPlan(res.Plan))
}

// TestSessionTakesTheStatusThatALaterMoveFindsItIn proves that a role with
// two statuses is compared with the latest one that a move gave its session.
func TestSessionTakesTheStatusThatALaterMoveFindsItIn(t *testing.T) {
	t.Parallel()
	p, id, getenv, _ := spawnByMove(t)
	b := p.spawnBackend.(*fakeBackend)
	b.startRef = "workspace:2"
	mustMove(t, p, developer, id, "in-review")
	b.findFound, b.findRef = true, "workspace:1"
	mustMove(t, p, coordinator, id, "rework")

	if _, err := p.PromptAck(developer, getenv); err != nil {
		t.Fatal(err)
	}
	b.findRef = "workspace:2"
	mustMove(t, p, developer, id, "in-review")

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Errorf("CheckStalePrompt = %+v, want nothing stale", n)
	}
	if got := sessionPrompt(t, p, id, "developer"); !slices.Equal(got, []string{PromptAcked}) {
		t.Errorf("developer sessions = %q, want one %q", got, PromptAcked)
	}
}

// TestEachSessionIsComparedWithItsOwnSpawnStatus proves that acs show does
// not compare an earlier session of an agent with the status of a later one.
func TestEachSessionIsComparedWithItsOwnSpawnStatus(t *testing.T) {
	t.Parallel()
	p, id, _, _ := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")
	parts, err := p.composeParts("developer", []profile.StatusRef{{Workflow: "delivery", Status: "rework"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.recordSessionSpawned(developer, id, SpawnPlan{Agent: "developer", SessionName: "second", PromptHash: hashText(joinParts(parts))},
		SpawnResult{Backend: "fake", Ref: "workspace:9"}); err != nil {
		t.Fatal(err)
	}

	if got := sessionPrompt(t, p, id, "developer"); !slices.Equal(got, []string{PromptCurrent, PromptStale}) {
		t.Errorf("developer sessions = %q, want the first current", got)
	}
}

// TestSessionWithNoSpawnStatusGetsNoStatusEntry proves the prompt of a task
// session that the log records no status for.
func TestSessionWithNoSpawnStatusGetsNoStatusEntry(t *testing.T) {
	t.Parallel()
	p, id, _, _ := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}

	parts, err := p.taskPromptParts(task, "developer", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range parts {
		if strings.Contains(pt.Name, "(delivery)") {
			t.Errorf("part %q is a status entry, want none", pt.Name)
		}
	}
	if !strings.Contains(joinParts(parts), "developer prose") {
		t.Error("the prompt holds no developer prose")
	}
}

// TestSessionGetsANoticeWhenTheProfileMovesItsStatusToAnotherRole proves
// that a change of owner is a change of prompt, not the end of the check.
func TestSessionGetsANoticeWhenTheProfileMovesItsStatusToAnotherRole(t *testing.T) {
	t.Parallel()
	p, id, getenv, dir := spawnByMove(t)
	mustMove(t, p, developer, id, "in-review")
	writeText(t, filepath.Join(dir, "profile.yaml"), strings.Replace(movingOnProfileYAML,
		"in-progress:       {category: active, owner: developer,", "in-progress:       {category: active, owner: reviewer,", 1))
	p, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}

	diff, err := p.PromptDiff(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "in-progress (delivery)") {
		t.Errorf("PromptDiff = %q, want the entry of the spawn status removed", diff)
	}
}

// TestSessionThatAcsUpStartsFreshKeepsTheStatus proves that a session that
// acs up starts after a resume that did not come up, while another role has
// the task, is compared with the status of the session it replaces, and
// that a later resume of it gets the same prompt.
func TestSessionThatAcsUpStartsFreshKeepsTheStatus(t *testing.T) {
	t.Parallel()
	for _, away := range []string{"in-review", "awaiting-decision"} {
		t.Run(away, func(t *testing.T) {
			p, id, getenv, _ := spawnByMove(t)
			b := p.spawnBackend.(*fakeBackend)
			b.startRef = "workspace:2"
			if away == "in-review" {
				mustMove(t, p, developer, id, away)
			} else {
				mustAsk(t, p, developer, id, "which colour?")
			}
			p.processTableFunc = func() ([]harness.Process, error) { return nil, nil }
			mustRawEvent(t, p, developer, time.Now(), TypeSessionStarted, id, SessionStarted{SessionID: "s-dev", PID: 4242, PIDStarted: reviveBase})

			b.startRef = "workspace:3"
			lines := upLines(t, p, b, UpOptions{All: true})
			if !strings.Contains(strings.Join(lines, "\n"), "started fresh") {
				t.Fatalf("acs up = %q, want a fresh developer session", lines)
			}
			fresh := b.startPlan
			if fresh.Agent != "developer" || fresh.PromptHash != getenv("ACS_PROMPT_HASH") {
				t.Fatalf("fresh session = %s, prompt %q, want the developer's spawn prompt", fresh.Agent, fresh.PromptText)
			}
			wantCurrent(t, p, id, envFromPlan(fresh))

			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			task, err := s.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			if got := task.spawnStatus("developer"); got != "in-progress" {
				t.Errorf("spawnStatus = %q, want in-progress", got)
			}
		})
	}
}

// TestSessionFirstRecordedInAnotherRolesStatusGetsNoStatusEntry proves that
// a session with no earlier one, which the log records while another role has
// the task, is not compared with that role's status.
func TestSessionFirstRecordedInAnotherRolesStatusGetsNoStatusEntry(t *testing.T) {
	t.Parallel()
	p, _ := movingOnProject(t, movingOnProfileYAML)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "in-review")
	if err := p.recordSessionSpawned(Actor{Name: "tester"}, task.ID, SpawnPlan{Agent: "tester", SessionName: "late"},
		SpawnResult{Backend: "fake", Ref: "workspace:9"}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status := got.spawnStatus("tester"); status != "" {
		t.Errorf("spawnStatus = %q, want none", status)
	}
}
