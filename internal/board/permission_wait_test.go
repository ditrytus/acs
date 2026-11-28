package board

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

// permissionWaitBoard returns a project with a task whose developer session
// started a turn, and the environment of that session's hooks.
func permissionWaitBoard(t *testing.T) (*Project, string, map[string]string) {
	t.Helper()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(p, task.ID, "developer")
	mustHook(t, env, harness.HookSessionStart, `{"session_id":"s-hook-1","source":"startup"}`)
	mustHook(t, env, harness.HookTurnStart, `{"session_id":"s-hook-1","prompt":"go"}`)
	return p, task.ID, env
}

func mustHook(t *testing.T, env map[string]string, kind harness.HookKind, stdin string) {
	t.Helper()
	if _, err := Hook(hookEnv(env), kind, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
}

func permissionRequest(tool string) string {
	return `{"session_id":"s-hook-1","hook_event_name":"PermissionRequest","tool_name":"` + tool + `"}`
}

func waitingLines(t *testing.T, p *Project, id string) []string {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range task.Events {
		if e.ShortType() == TypeSessionWaiting {
			lines = append(lines, Describe(e))
		}
	}
	return lines
}

func TestAPermissionRequestIsAWaitWithItsKindAndTool(t *testing.T) {
	for tool, want := range map[string]struct{ kind, words string }{
		"Bash":            {"permission", "waits for a permission to use Bash"},
		"ExitPlanMode":    {"plan", "waits for the approval of its plan"},
		"AskUserQuestion": {"question", "waits for an answer to its question"},
	} {
		t.Run(tool, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest(tool))

			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			task, _ := s.Task(id)
			last := task.Events[len(task.Events)-1]
			var d SessionWaiting
			if err := last.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if string(d.Kind) != want.kind || d.Tool != tool {
				t.Errorf("data = %+v, want kind %q and tool %q", d, want.kind, tool)
			}
			if line := "developer " + want.words + " on **" + id + "**, in its own window"; !strings.HasSuffix(Describe(last), line) {
				t.Errorf("line = %q, want it to end %q", Describe(last), line)
			}
			if task.WaitingMessage != want.words {
				t.Errorf("WaitingMessage = %q, want %q", task.WaitingMessage, want.words)
			}
		})
	}
}

func TestAWaitOfASessionThatAlreadyWaitsWritesNothing(t *testing.T) {
	for name, second := range map[string]struct {
		kind  harness.HookKind
		stdin string
	}{
		"the late notification": {harness.HookWaiting, permissionPromptStdin},
		"a second request":      {harness.HookPermissionRequest, permissionRequest("Edit")},
	} {
		t.Run(name, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest("Bash"))
			mustHook(t, env, second.kind, second.stdin)

			if lines := waitingLines(t, p, id); len(lines) != 1 {
				t.Errorf("waiting lines = %q, want only the first", lines)
			}
		})
	}
}

func TestAWaitAfterASignOfTheSessionIsWritten(t *testing.T) {
	for name, between := range map[string]struct {
		kind  harness.HookKind
		stdin string
	}{
		"a tool use":      {harness.HookToolUse, `{"session_id":"s-hook-1","tool_name":"Bash"}`},
		"a queued prompt": {harness.HookTurnStart, `{"session_id":"s-hook-1","prompt":"no, do this"}`},
		"a stop":          {harness.HookStop, `{"session_id":"s-hook-1","last_assistant_message":"done"}`},
	} {
		t.Run(name, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest("Bash"))
			mustHook(t, env, between.kind, between.stdin)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest("Edit"))

			if lines := waitingLines(t, p, id); len(lines) != 2 {
				t.Errorf("waiting lines = %q, want two", lines)
			}
		})
	}
}

func TestAPermissionRequestWithNoToolNameWritesNothing(t *testing.T) {
	p, id, env := permissionWaitBoard(t)
	mustHook(t, env, harness.HookPermissionRequest, `{"session_id":"s-hook-1"}`)

	if lines := waitingLines(t, p, id); len(lines) != 0 {
		t.Errorf("waiting lines = %q, want none", lines)
	}
}
