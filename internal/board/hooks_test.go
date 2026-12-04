package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// hookEnv builds a getenv function from a map, standing in for a real
// Claude Code session's environment. claudecode is registered as a side
// effect of another file in this package importing it (spawn_test.go), so
// CLAUDECODE alone is enough for [harness.Detect] to find it.
func hookEnv(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func fullHookEnv(t testing.TB, p *Project, task, agent string) map[string]string {
	return map[string]string{
		"ACS_BOARD":              p.Root,
		"ACS_TASK":               task,
		"ACS_AGENT":              agent,
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": sessionOf(t),
	}
}

// lockLogForTest holds the log file's exclusive lock until the returned
// function runs, standing in for a different, slow writer.
func lockLogForTest(t *testing.T, path string) func() {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}

func TestHookDoesNothingWithoutBoardOrAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	full := fullHookEnv(t, p, task.ID, "coordinator")

	for _, missing := range []string{"ACS_BOARD", "ACS_AGENT"} {
		t.Run("missing "+missing, func(t *testing.T) {
			env := maps.Clone(full)
			delete(env, missing)
			if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{}`)); err != nil {
				t.Errorf("err = %v, want nil", err)
			}
		})
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Events) != 2 { // project.created, task.created
		t.Fatalf("got %d events, want no hook events recorded: %v", len(s.Events), s.Events)
	}
}

// TestHookRecordsAProjectSessionWithNoTask covers a project-scope session
// (the coordinator, with no ACS_TASK): the hook still records, with the
// project as the event's subject, like [TypeProjectCreated].
func TestHookRecordsAProjectSessionWithNoTask(t *testing.T) {
	t.Parallel()
	p := personal(t)
	env := fullHookEnv(t, p, "", "coordinator")

	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(fmt.Sprintf(`{"session_id":%q,"cwd":"/work"}`, sessionOf(t)))); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	last := s.Events[len(s.Events)-1]
	if last.ShortType() != TypeSessionStarted || last.Subject != "" || last.Actor != "coordinator" || last.ActorSession != sessionOf(t) {
		t.Fatalf("last event = %+v", last)
	}
}

func TestHookDoesNothingForATaskThatDoesNotExist(t *testing.T) {
	t.Parallel()
	p := personal(t)
	env := fullHookEnv(t, p, "T-999", "coordinator")
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(fmt.Sprintf(`{"session_id":%q,"cwd":"/tmp"}`, sessionOf(t)))); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Events) != 1 { // project.created only
		t.Fatalf("got %d events, want no hook event for a missing task", len(s.Events))
	}
}

func TestHookRefusesAnUnknownAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	env := fullHookEnv(t, p, task.ID, "not-an-agent-type")
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(fmt.Sprintf(`{"session_id":%q}`, sessionOf(t)))); err == nil {
		t.Error("an unknown ACS_AGENT must be an error")
	}
}

func TestHookRefusesWhenNoHarnessRecognizesTheEnvironment(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	env := map[string]string{"ACS_BOARD": p.Root, "ACS_TASK": task.ID, "ACS_AGENT": "coordinator"}
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{}`)); err == nil {
		t.Error("an environment with no recognizable harness must be an error")
	}
}

func TestHookRecordsSessionStarted(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t))
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionStarted || last.Actor != "developer" || last.ActorSession != sessionOf(t) {
		t.Fatalf("last event = %+v", last)
	}
	var d SessionStarted
	if err := last.DecodeData(&d); err != nil || d.Cwd != "/work/dir" || d.SessionID != sessionOf(t) {
		t.Errorf("data = %+v, %v", d, err)
	}
}

// TestHookRecordsSessionStartedWithTheRunningVersion proves acceptance
// criterion 1: a session.started event carries the running binary's own
// [version.Version].
func TestHookRecordsSessionStartedWithTheRunningVersion(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withVersion(t, "v7.7.7")
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t))
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	var d SessionStarted
	if err := tt.Events[len(tt.Events)-1].DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.Version != "v7.7.7" {
		t.Errorf("session.started Version = %q, want %q", d.Version, "v7.7.7")
	}
}

func TestHookRecordsSessionEndedWithReason(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"SessionEnd","reason":"other"}`, sessionOf(t))
	if _, err := Hook(hookEnv(env), harness.HookSessionEnd, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionEnded {
		t.Fatalf("last event type = %q", last.ShortType())
	}
	var d SessionEnded
	if err := last.DecodeData(&d); err != nil || d.Reason != "other" {
		t.Errorf("data = %+v, %v", d, err)
	}
}

func TestHookRecordsTurnStartedWithTheFirstLineOfThePrompt(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	prompt := "ACS-1 is now in-progress: read acs show ACS-1\nsecond line " + strings.Repeat("x", 200)
	stdin, err := json.Marshal(map[string]string{"session_id": sessionOf(t), "cwd": "/work/dir", "hook_event_name": "UserPromptSubmit", "prompt": prompt})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Hook(hookEnv(env), harness.HookTurnStart, stdin); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionTurnStarted {
		t.Fatalf("last event type = %q", last.ShortType())
	}
	var d SessionTurnStarted
	if err := last.DecodeData(&d); err != nil || d.Text != "ACS-1 is now in-progress: read acs show ACS-1" || d.SessionID != sessionOf(t) {
		t.Errorf("data = %+v, %v", d, err)
	}
}

func TestHookRecordsSessionStoppedAndTruncatesTheMessageTail(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	long := strings.Repeat("a", 600)
	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"Stop","last_assistant_message":%q}`, sessionOf(t), long)
	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionStopped {
		t.Fatalf("last event type = %q", last.ShortType())
	}
	var d SessionStopped
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if len(d.MessageTail) != 500 || d.MessageTail != long[100:] {
		t.Errorf("MessageTail has %d chars, want the last 500", len(d.MessageTail))
	}
}

// permissionPromptStdin and idlePromptStdin return real Claude Code
// Notification hook payloads, captured the same way as sessionStartPayload and
// its siblings in the claudecode package's own tests: a permission request left
// unanswered, and an ordinary idle wait, from a real interactive session. Each
// payload names the session of t.
func permissionPromptStdin(t testing.TB) string {
	return fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"Notification","message":"Claude needs your permission","notification_type":"permission_prompt"}`, sessionOf(t))
}

func idlePromptStdin(t testing.TB) string {
	return fmt.Sprintf(`{"session_id":%q,"cwd":"/work/dir","hook_event_name":"Notification","message":"Claude is waiting for your input","notification_type":"idle_prompt"}`, sessionOf(t))
}

func TestHookRecordsSessionWaitingForAPermissionPrompt(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	if _, err := Hook(hookEnv(env), harness.HookWaiting, []byte(permissionPromptStdin(t))); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionWaiting || last.Actor != "developer" || last.ActorSession != sessionOf(t) {
		t.Fatalf("last event = %+v", last)
	}
	var d SessionWaiting
	if err := last.DecodeData(&d); err != nil || d.Message != "Claude needs your permission" || d.Cwd != "/work/dir" {
		t.Errorf("data = %+v, %v", d, err)
	}
	if tt.WaitingSince.IsZero() || tt.WaitingAgent != "developer" || tt.WaitingMessage != d.Message {
		t.Errorf("task waiting state = %+v", tt)
	}
}

func TestHookFiltersAnIdlePromptEndToEnd(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	if _, err := Hook(hookEnv(env), harness.HookWaiting, []byte(idlePromptStdin(t))); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if !tt.WaitingSince.IsZero() {
		t.Errorf("an idle_prompt must not be recorded as waiting: %+v", tt)
	}
	for _, e := range tt.Events {
		if e.ShortType() == TypeSessionWaiting {
			t.Errorf("an idle_prompt appended a session.waiting event: %+v", e)
		}
	}
}

func TestRecordHookSkipsAFilteredWaitingNotification(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if err := p.RecordHook(developer, task.ID, harness.HookWaiting, harness.HookData{SessionID: sessionOf(t)}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if !tt.WaitingSince.IsZero() {
		t.Errorf("an empty WaitMessage must not be recorded: %+v", tt)
	}
	for _, e := range tt.Events {
		if e.ShortType() == TypeSessionWaiting {
			t.Errorf("a filtered notification appended a session.waiting event: %+v", e)
		}
	}
}

func TestWaitingClearsOnALaterEventFromTheSameAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")

	if err := p.NoteTask(developer, task.ID, "back now"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if !tt.WaitingSince.IsZero() || tt.WaitingAgent != "" || tt.WaitingMessage != "" {
		t.Errorf("a later event from the waiting agent must clear it: %+v", tt)
	}
}

func TestWaitingClearsOnSessionStoppedOrEnded(t *testing.T) {
	t.Parallel()
	for _, kind := range []harness.HookKind{harness.HookStop, harness.HookSessionEnd} {
		t.Run(string(kind), func(t *testing.T) {
			p := personal(t)
			task := mustCreate(t, p, "work")
			mustMove(t, p, coordinator, task.ID, "in-progress")
			mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")

			if err := p.RecordHook(developer, task.ID, kind, harness.HookData{SessionID: "s-dev"}); err != nil {
				t.Fatal(err)
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			tt, _ := s.Task(task.ID)
			if !tt.WaitingSince.IsZero() {
				t.Errorf("%s must clear waiting: %+v", kind, tt)
			}
		})
	}
}

func TestWaitingIsNotClearedByADifferentActor(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")

	if err := p.NoteTask(coordinator, task.ID, "checking in"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if tt.WaitingSince.IsZero() {
		t.Error("a different actor's event must not clear another agent's waiting state")
	}
}

func TestWaitingClearsWhenTheTaskMoves(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")

	mustMove(t, p, developer, task.ID, "review")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if !tt.WaitingSince.IsZero() {
		t.Error("a move away from the status must clear waiting, whoever moves it")
	}
}

func TestAWaitAfterAnotherEventOfTheSessionIsANewWait(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "first")
	if err := p.NoteTask(developer, task.ID, "back now"); err != nil {
		t.Fatal(err)
	}
	mustWait(t, p, developer, task.ID, "second")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task.ID)
	if tt.WaitingMessage != "second" {
		t.Errorf("WaitingMessage = %q, want the latest notification", tt.WaitingMessage)
	}
}

func TestHookGivesUpWhenTheLockIsHeld(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	p.hookLockTimeout = 100 * time.Millisecond

	unlock := lockLogForTest(t, p.Log.Path())
	defer unlock()

	err := p.RecordHook(developer, task.ID, harness.HookSessionStart, harness.HookData{SessionID: sessionOf(t)})
	if err == nil {
		t.Fatal("RecordHook must fail while the log is locked")
	}
}

// noACSEnv builds a getenv function that carries the harness's own
// variables but none of ACS_BOARD, ACS_AGENT or ACS_TASK: a session resumed
// by hand, outside the launcher that exports them.
func noACSEnv(session string) func(string) string {
	return hookEnv(map[string]string{
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": session,
	})
}

// TestHookActsFromARecordWithNoEnvironment proves acceptance criterion 1: a
// hook with no environment and a [SessionRecord] acts as the recorded
// session, both its actor and its task. The record itself comes from a real
// SessionStart hook run with the environment present, the same one
// [Project.recordSessionStart] writes at a real session's own start.
func TestHookActsFromARecordWithNoEnvironment(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	full := fullHookEnv(t, p, task.ID, "developer")

	startStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t), p.Root)
	if _, err := Hook(hookEnv(full), harness.HookSessionStart, []byte(startStdin)); err != nil {
		t.Fatal(err)
	}

	stopStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"Stop","last_assistant_message":"done"}`, sessionOf(t), p.Root)
	if _, err := Hook(noACSEnv(sessionOf(t)), harness.HookStop, []byte(stopStdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionStopped || last.Actor != "developer" || last.ActorSession != sessionOf(t) {
		t.Fatalf("last event = %+v, want a session.stopped for developer with its own session", last)
	}
}

// TestHookProjectSessionActsFromARecordWithNoEnvironment covers the same
// fallback for a project-scope session (no ACS_TASK at all): the recorded
// event's subject stays the project, exactly as it would with the
// environment present.
func TestHookProjectSessionActsFromARecordWithNoEnvironment(t *testing.T) {
	t.Parallel()
	p := personal(t)
	full := fullHookEnv(t, p, "", "coordinator")

	startStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t), p.Root)
	if _, err := Hook(hookEnv(full), harness.HookSessionStart, []byte(startStdin)); err != nil {
		t.Fatal(err)
	}

	endStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionEnd","reason":"other"}`, sessionOf(t), p.Root)
	if _, err := Hook(noACSEnv(sessionOf(t)), harness.HookSessionEnd, []byte(endStdin)); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	last := s.Events[len(s.Events)-1]
	if last.ShortType() != TypeSessionEnded || last.Subject != "" || last.Actor != "coordinator" || last.ActorSession != sessionOf(t) {
		t.Fatalf("last event = %+v, want a session.ended for the project", last)
	}
}

// TestHookWithNoEnvironmentAndNoRecordWritesNothing proves the other half
// of acceptance criterion 1: with neither the environment nor a record, a
// hook still does nothing, the same as it always has.
func TestHookWithNoEnvironmentAndNoRecordWritesNothing(t *testing.T) {
	t.Parallel()
	p := personal(t)
	stdin := fmt.Sprintf(`{"session_id":"s-never-started","cwd":%q}`, p.Root)
	if _, err := Hook(noACSEnv("s-never-started"), harness.HookStop, []byte(stdin)); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Events) != 1 { // project.created only
		t.Fatalf("got %d events, want no hook event with no record and no environment: %v", len(s.Events), s.Events)
	}
}

// startThenLoseEnv starts session with the environment present, and returns
// the task it works on.
func startThenLoseEnv(t *testing.T, p *Project, session string) *Task {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionStart","source":"startup"}`, session, t.TempDir())
	if _, err := Hook(hookEnv(fullHookEnv(t, p, task.ID, "developer")), harness.HookSessionStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
	return task
}

// hookOutsideTheBoard runs the kind hook of session with no acs variable, from
// a directory that has no acs.yaml above it.
func hookOutsideTheBoard(t *testing.T, kind harness.HookKind, session string) {
	t.Helper()
	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"source":"resume","reason":"other"}`, session, t.TempDir())
	if _, err := Hook(noACSEnv(session), kind, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
}

func startedOn(t *testing.T, p *Project, id string) int {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	return countType(task, TypeSessionStarted)
}

func TestHookWithNoEnvironmentFindsItsSessionFromOutsideTheBoard(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	task := startThenLoseEnv(t, p, "s-worktree")

	hookOutsideTheBoard(t, harness.HookSessionStart, "s-worktree")

	if n := startedOn(t, p, task.ID); n != 2 {
		t.Errorf("session.started events = %d, want 2", n)
	}
}

func TestHookOfAnEndedSessionStaysQuietOutsideTheBoard(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	task := startThenLoseEnv(t, p, "s-done")
	hookOutsideTheBoard(t, harness.HookSessionEnd, "s-done")

	hookOutsideTheBoard(t, harness.HookSessionStart, "s-done")

	if n := startedOn(t, p, task.ID); n != 1 {
		t.Errorf("session.started events = %d, want 1", n)
	}
	entries, err := os.ReadDir(filepath.Join(os.Getenv("XDG_STATE_HOME"), "acs", "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("index entries = %v, want none", entries)
	}
}

func TestToolUseIndexesASessionThatStartedWithNoIndexEntry(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	task := startThenLoseEnv(t, p, "s-old")
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	stdin := fmt.Sprintf(`{"session_id":"s-old","cwd":%q,"tool_name":"Bash"}`, t.TempDir())
	if _, err := Hook(hookEnv(fullHookEnv(t, p, task.ID, "developer")), harness.HookToolUse, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
	hookOutsideTheBoard(t, harness.HookSessionStart, "s-old")

	if n := startedOn(t, p, task.ID); n != 2 {
		t.Errorf("session.started events = %d, want 2", n)
	}
}

func TestSessionStartSucceedsWithAnIndexThatCannotBeWritten(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked)

	stdin := fmt.Sprintf(`{"session_id":"s-blocked","cwd":%q,"source":"startup"}`, p.Root)
	if _, err := Hook(hookEnv(fullHookEnv(t, p, "", "coordinator")), harness.HookSessionStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	if _, ok, err := readSessionRecord(p.Root, "s-blocked"); err != nil || !ok {
		t.Errorf("record: ok=%v err=%v, want a record", ok, err)
	}
}

func TestPruneSessionRecordsIndexesTheRecordsItKeeps(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	task := startThenLoseEnv(t, p, "s-before")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.PruneSessionRecords(s); err != nil {
		t.Fatal(err)
	}
	hookOutsideTheBoard(t, harness.HookSessionStart, "s-before")

	if n := startedOn(t, p, task.ID); n != 2 {
		t.Errorf("session.started events = %d, want 2", n)
	}
}

// TestSessionStartWritesASessionRecord covers the write side of
// [SessionRecord]: a SessionStart hook with the environment present writes
// one under [SessionRecordDir], keyed by the session ID, naming its own
// agent, board, task and project.
func TestSessionStartWritesASessionRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	stdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t), p.Root)
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	rec, ok, err := readSessionRecord(p.Root, sessionOf(t))
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("no session record was written")
	}
	if rec.Agent != "developer" || rec.Board != p.Root || rec.Task != task.ID || rec.Name != p.Config.Name {
		t.Errorf("record = %+v, want agent developer, board %s, task %s, name %s", rec, p.Root, task.ID, p.Config.Name)
	}
}

// TestSessionEndRemovesTheSessionRecord proves acceptance criterion 1's
// third case: session-end removes the record a session-start wrote.
func TestSessionEndRemovesTheSessionRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")

	startStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionStart","source":"startup"}`, sessionOf(t), p.Root)
	if _, err := Hook(hookEnv(env), harness.HookSessionStart, []byte(startStdin)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := readSessionRecord(p.Root, sessionOf(t)); err != nil || !ok {
		t.Fatalf("record not written before session-end: ok=%v err=%v", ok, err)
	}

	endStdin := fmt.Sprintf(`{"session_id":%q,"cwd":%q,"hook_event_name":"SessionEnd","reason":"other"}`, sessionOf(t), p.Root)
	if _, err := Hook(hookEnv(env), harness.HookSessionEnd, []byte(endStdin)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := readSessionRecord(p.Root, sessionOf(t)); err != nil || ok {
		t.Fatalf("record still present after session-end: ok=%v err=%v", ok, err)
	}
}

// TestPruneSessionRecordsRemovesOnlyEndedSessions covers `acs check`'s own
// use of [Project.PruneSessionRecords]: a record whose session already has
// a session.ended event in the log is stale and removed; a record whose
// session has not ended is left alone.
func TestPruneSessionRecordsRemovesOnlyEndedSessions(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if err := p.RecordHook(developer, task.ID, harness.HookSessionStart, harness.HookData{SessionID: sessionOf(t) + "-ended"}); err != nil {
		t.Fatal(err)
	}
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t) + "-ended"}, task.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordHook(developer, task.ID, harness.HookSessionEnd, harness.HookData{SessionID: sessionOf(t) + "-ended"}); err != nil {
		t.Fatal(err)
	}
	// A real session-end would have removed this itself; write it back to
	// stand in for the crash this prune exists to clean up after.
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t) + "-ended"}, task.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t) + "-live"}, task.ID); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	removed, err := p.PruneSessionRecords(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != sessionOf(t)+"-ended.json" {
		t.Fatalf("removed = %v, want only %s", removed, sessionOf(t)+"-ended.json")
	}
	if _, ok, _ := readSessionRecord(p.Root, sessionOf(t)+"-live"); !ok {
		t.Error("PruneSessionRecords removed a record for a session that has not ended")
	}
}

// TestPruneSessionRecordsLeavesAFileThatIsNoSessionRecord covers a name
// that does not end in .json: it is no session record, even when the whole
// name is the ID of an ended session.
func TestPruneSessionRecordsLeavesAFileThatIsNoSessionRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: sessionOf(t) + "-ended"})
	injectEvent(t, p, "developer", TypeSessionEnded, task.ID, SessionEnded{SessionID: sessionOf(t) + "-ended"})

	dir := filepath.Join(p.Root, PromptDir, SessionRecordDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, sessionOf(t)+"-ended")
	if err := os.WriteFile(other, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	removed, err := p.PruneSessionRecords(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 0 {
		t.Errorf("removed = %v, want nothing", removed)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("the file is gone: %v", err)
	}
}
