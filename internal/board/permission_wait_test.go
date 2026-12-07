package board

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// permissionWaitBoard returns a project with a task whose developer session
// started a turn, and the environment of that session's hooks.
func permissionWaitBoard(t *testing.T) (*Project, string, map[string]string) {
	t.Helper()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")
	mustHook(t, env, harness.HookSessionStart, fmt.Sprintf(`{"session_id":%q,"source":"startup"}`, sessionOf(t)))
	mustHook(t, env, harness.HookTurnStart, fmt.Sprintf(`{"session_id":%q,"prompt":"go"}`, sessionOf(t)))
	return p, task.ID, env
}

func mustHook(t *testing.T, env map[string]string, kind harness.HookKind, stdin string) {
	t.Helper()
	if _, err := Hook(hookEnv(env), kind, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
}

func permissionRequest(t testing.TB, tool string) string {
	return fmt.Sprintf(`{"session_id":%q,"hook_event_name":"PermissionRequest","tool_name":%q}`, sessionOf(t), tool)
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
	for _, e := range task.events {
		if e.ShortType() == TypeSessionWaiting {
			lines = append(lines, Describe(e))
		}
	}
	return lines
}

func TestAPermissionRequestIsAWaitWithItsKindAndTool(t *testing.T) {
	t.Parallel()
	for tool, want := range map[string]struct{ kind, words string }{
		"Bash":            {"permission", "waits for a permission to use Bash"},
		"ExitPlanMode":    {"plan", "waits for the approval of its plan"},
		"AskUserQuestion": {"question", "waits for an answer to its question"},
	} {
		t.Run(tool, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, tool))

			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			task, _ := s.Task(id)
			last := task.events[len(task.events)-1]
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
	t.Parallel()
	for name, second := range map[string]struct {
		kind  harness.HookKind
		stdin func(testing.TB) string
	}{
		"the late notification": {harness.HookWaiting, permissionPromptStdin},
		"a second request":      {harness.HookPermissionRequest, func(t testing.TB) string { return permissionRequest(t, "Edit") }},
	} {
		t.Run(name, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, "Bash"))
			mustHook(t, env, second.kind, second.stdin(t))

			if lines := waitingLines(t, p, id); len(lines) != 1 {
				t.Errorf("waiting lines = %q, want only the first", lines)
			}
		})
	}
}

func TestAWaitAfterASignOfTheSessionIsWritten(t *testing.T) {
	t.Parallel()
	for name, between := range map[string]struct {
		kind  harness.HookKind
		stdin func(testing.TB) string
	}{
		"a tool use": {harness.HookToolUse, func(t testing.TB) string { return fmt.Sprintf(`{"session_id":%q,"tool_name":"Bash"}`, sessionOf(t)) }},
		"a queued prompt": {harness.HookTurnStart, func(t testing.TB) string {
			return fmt.Sprintf(`{"session_id":%q,"prompt":"no, do this"}`, sessionOf(t))
		}},
		"a stop": {harness.HookStop, func(t testing.TB) string {
			return fmt.Sprintf(`{"session_id":%q,"last_assistant_message":"done"}`, sessionOf(t))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, "Bash"))
			mustHook(t, env, between.kind, between.stdin(t))
			mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, "Edit"))

			if lines := waitingLines(t, p, id); len(lines) != 2 {
				t.Errorf("waiting lines = %q, want two", lines)
			}
		})
	}
}

func TestAPermissionRequestWithNoToolNameWritesNothing(t *testing.T) {
	t.Parallel()
	p, id, env := permissionWaitBoard(t)
	mustHook(t, env, harness.HookPermissionRequest, fmt.Sprintf(`{"session_id":%q}`, sessionOf(t)))

	if lines := waitingLines(t, p, id); len(lines) != 0 {
		t.Errorf("waiting lines = %q, want none", lines)
	}
}

func TestAToolUseAfterAWaitEndsTheTasksWaitingMark(t *testing.T) {
	t.Parallel()
	p, id, env := permissionWaitBoard(t)
	mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, "Bash"))
	marked := func() (needs int, cell string) {
		t.Helper()
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		task, _ := s.Task(id)
		return len(unwrap(p.NeedsYouView(s)).Waiting), strings.Join(p.waitsFor(s, task, profile.CategoryActive), ", ")
	}
	if needs, cell := marked(); needs != 1 || !strings.Contains(cell, "waits for input") {
		t.Fatalf("before the tool use: %d waiting, cell %q", needs, cell)
	}

	mustHook(t, env, harness.HookToolUse, fmt.Sprintf(`{"session_id":%q,"tool_name":"Bash"}`, sessionOf(t)))

	if needs, cell := marked(); needs != 0 || cell != "" {
		t.Errorf("after the tool use: %d waiting, cell %q, want no mark", needs, cell)
	}
}

func TestTheSessionAndTheNeedsYouViewsNameWhatTheSessionWaitsFor(t *testing.T) {
	t.Parallel()
	p, id, env := permissionWaitBoard(t)
	mustHook(t, env, harness.HookPermissionRequest, permissionRequest(t, "Bash"))

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, _ := s.Task(id)
	const words = "waits for a permission to use Bash"
	views := unwrap(p.SessionViews(task))
	if len(views) != 1 || views[0].State != "waiting" || views[0].Message != words || views[0].Waits != words {
		t.Errorf("session views = %+v, want one that %s", views, words)
	}
	if w := unwrap(p.NeedsYouView(s)).Waiting; len(w) != 1 || w[0].Message != words || w[0].Waits != words {
		t.Errorf("needs-you waiting = %+v, want one that %s", w, words)
	}
}
