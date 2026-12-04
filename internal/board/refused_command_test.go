package board

import (
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// refusedEvents sends the tool start of a shell command through
// [Project.dispatchHook] with the harness h, and returns the refusal and the
// session.command-refused events of the log.
func refusedEvents(t *testing.T, p *Project, h harness.Harness, task, command string) ([]byte, []SessionCommandRefused) {
	t.Helper()
	a := Actor{Name: "developer", Session: "s-refused"}
	data := harness.HookData{SessionID: a.Session, ToolName: "Bash", Command: command}
	output, err := p.dispatchHook(h, p.getenv, harness.HookToolStart, a, task, data, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var refused []SessionCommandRefused
	for _, e := range events {
		if e.ShortType() == TypeSessionCommandRefused {
			var d SessionCommandRefused
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			refused = append(refused, d)
		}
	}
	return output, refused
}

func refusalProject(t *testing.T) (*Project, string) {
	t.Helper()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	p.getenv = func(string) string { return "" }
	p.ancestorsFunc = func() ([]harness.Process, error) { return nil, nil }
	return p, task.ID
}

func claudeCodeHarness(t *testing.T) harness.Harness {
	t.Helper()
	h, err := harness.Get("claude-code")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestARefusedCommandIsRecordedAndCut(t *testing.T) {
	t.Parallel()
	p, task := refusalProject(t)
	command := "pkill x # " + strings.Repeat("ż", 3000)
	output, refused := refusedEvents(t, p, claudeCodeHarness(t), task, command)
	if !strings.Contains(string(output), `"permissionDecision":"deny"`) {
		t.Errorf("output = %s, want a refusal", output)
	}
	want := SessionCommandRefused{SessionID: "s-refused", Name: "pkill", Command: string([]rune(command)[:2000])}
	if len(refused) != 1 || refused[0] != want {
		t.Errorf("events = %+v, want one for pkill with the first 2000 characters", refused)
	}
}

func TestARefusedCommandOfATaskThatDoesNotExistIsNotRecorded(t *testing.T) {
	t.Parallel()
	p, _ := refusalProject(t)
	output, refused := refusedEvents(t, p, claudeCodeHarness(t), "T-999", "pkill x")
	if output == nil || len(refused) != 0 {
		t.Errorf("output = %s, events = %+v, want a refusal and no event", output, refused)
	}
}

func TestANestedRunIsRefusedAndNotRecorded(t *testing.T) {
	t.Parallel()
	p, task := refusalProject(t)
	cc := func(pid int) harness.Process { return harness.Process{PID: pid, Args: "claude -p ok"} }
	started := time.Now().Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{100: started, 200: started})
	p.getenv = func(k string) string {
		if k == HarnessPIDEnv {
			return "100"
		}
		return ""
	}
	p.ancestorsFunc = func() ([]harness.Process, error) { return []harness.Process{cc(200), cc(100)}, nil }
	output, refused := refusedEvents(t, p, claudeCodeHarness(t), task, "pkill x")
	if output == nil || len(refused) != 0 {
		t.Errorf("output = %s, events = %+v, want a refusal and no event", output, refused)
	}
}

func TestAHarnessThatCannotRefuseRecordsTheToolStart(t *testing.T) {
	t.Parallel()
	p, task := refusalProject(t)
	output, refused := refusedEvents(t, p, fakeHarness{}, task, "pkill x")
	if output != nil || len(refused) != 0 {
		t.Errorf("output = %s, events = %+v, want neither", output, refused)
	}
	rec, ok, err := readSessionRecord(p.Root, "s-refused")
	if err != nil || !ok || len(rec.calls()) != 1 || rec.calls()[0].Tool != "Bash" {
		t.Errorf("record = %+v, %v, %v, want the running Bash call", rec, ok, err)
	}
}
