package board

import (
	"fmt"
	"maps"
	"os"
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

func fullHookEnv(p *Project, task, agent string) map[string]string {
	return map[string]string{
		"ACS_BOARD":              p.Root,
		"ACS_TASK":               task,
		"ACS_AGENT":              agent,
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-hook-1",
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

func TestHookDoesNothingWithoutFullEnvironment(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	full := fullHookEnv(p, task.ID, "coordinator")

	for _, missing := range []string{"ACS_BOARD", "ACS_TASK", "ACS_AGENT"} {
		t.Run("missing "+missing, func(t *testing.T) {
			env := maps.Clone(full)
			delete(env, missing)
			if err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{}`)); err != nil {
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

func TestHookDoesNothingForATaskThatDoesNotExist(t *testing.T) {
	p := personal(t)
	env := fullHookEnv(p, "T-999", "coordinator")
	if err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{"session_id":"s-1","cwd":"/tmp"}`)); err != nil {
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
	p := personal(t)
	task := mustCreate(t, p, "work")
	env := fullHookEnv(p, task.ID, "not-an-agent-type")
	if err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{"session_id":"s-1"}`)); err == nil {
		t.Error("an unknown ACS_AGENT must be an error")
	}
}

func TestHookRefusesWhenNoHarnessRecognizesTheEnvironment(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	env := map[string]string{"ACS_BOARD": p.Root, "ACS_TASK": task.ID, "ACS_AGENT": "coordinator"}
	if err := Hook(hookEnv(env), harness.HookSessionStart, []byte(`{}`)); err == nil {
		t.Error("an environment with no recognizable harness must be an error")
	}
}

func TestHookRecordsSessionStarted(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(p, task.ID, "developer")

	stdin := `{"session_id":"s-hook-1","cwd":"/work/dir","hook_event_name":"SessionStart","source":"startup"}`
	if err := Hook(hookEnv(env), harness.HookSessionStart, []byte(stdin)); err != nil {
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
	if last.ShortType() != TypeSessionStarted || last.Actor != "developer" || last.ActorSession != "s-hook-1" {
		t.Fatalf("last event = %+v", last)
	}
	var d SessionStarted
	if err := last.DecodeData(&d); err != nil || d.Cwd != "/work/dir" || d.SessionID != "s-hook-1" {
		t.Errorf("data = %+v, %v", d, err)
	}
}

func TestHookRecordsSessionEndedWithReason(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(p, task.ID, "developer")

	stdin := `{"session_id":"s-hook-1","cwd":"/work/dir","hook_event_name":"SessionEnd","reason":"other"}`
	if err := Hook(hookEnv(env), harness.HookSessionEnd, []byte(stdin)); err != nil {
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

func TestHookRecordsSessionStoppedAndTruncatesTheMessageTail(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(p, task.ID, "developer")

	long := strings.Repeat("a", 600)
	stdin := fmt.Sprintf(`{"session_id":"s-hook-1","cwd":"/work/dir","hook_event_name":"Stop","last_assistant_message":%q}`, long)
	if err := Hook(hookEnv(env), harness.HookStop, []byte(stdin)); err != nil {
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

func TestHookGivesUpWhenTheLockIsHeld(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	p.hookLockTimeout = 100 * time.Millisecond

	unlock := lockLogForTest(t, p.Log.Path())
	defer unlock()

	err := p.RecordHook(developer, task.ID, harness.HookSessionStart, harness.HookData{SessionID: "s-1"})
	if err == nil {
		t.Fatal("RecordHook must fail while the log is locked")
	}
}
