package board

import (
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// TestANestedHarnessRunRecordsNothingAndTheSessionsOwnHooksRecord proves,
// through the log, the cases of [Project.dispatchHook]: a hook whose nearest
// harness ancestor is not the process ACS_HARNESS_PID names, and that
// process is an ancestor further up, is nested and records nothing; the
// hook of the session itself, a hook with no harness ancestor, and a hook
// with a stale variable record as before.
func TestANestedHarnessRunRecordsNothingAndTheSessionsOwnHooksRecord(t *testing.T) {
	t.Parallel()
	sh := harness.Process{PID: 900, Args: "sh -c hook"}
	cc := func(pid int) harness.Process { return harness.Process{PID: pid, Args: "claude -p ok"} }
	tests := []struct {
		name      string
		ancestors []harness.Process
		env       string
		wantPID   int // 0: the log gains no event
	}{
		{"nested: the variable's process is further up", []harness.Process{sh, cc(200), {PID: 150, Args: "zsh"}, cc(100)}, "100", 0},
		{"own: the ancestor is the variable's process", []harness.Process{sh, cc(100)}, "100", 100},
		{"own: no variable", []harness.Process{sh, cc(100)}, "", 100},
		{"unknown: no ancestor, the variable decides", []harness.Process{sh}, "100", 100},
		{"stale: the variable's process is not an ancestor", []harness.Process{sh, cc(200)}, "100", 200},
	}
	kinds := []harness.HookKind{harness.HookSessionStart, harness.HookStop, harness.HookTurnStart}
	for _, tc := range tests {
		for _, kind := range kinds {
			t.Run(tc.name+"/"+string(kind), func(t *testing.T) {
				p := personal(t)
				task := mustCreate(t, p, "work")
				mustMove(t, p, coordinator, task.ID, "in-progress")
				started := time.Now().Add(-time.Hour)
				p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{100: started, 200: started})
				p.getenv = func(k string) string {
					if k == HarnessPIDEnv {
						return tc.env
					}
					return ""
				}
				p.ancestorsFunc = func() ([]harness.Process, error) { return tc.ancestors, nil }
				before, err := p.Log.ReadAll()
				if err != nil {
					t.Fatal(err)
				}

				h, err := harness.Get("claude-code")
				if err != nil {
					t.Fatal(err)
				}
				a := Actor{Name: "developer", Session: "s-nested"}
				data := harness.HookData{SessionID: "s-nested", ToolName: "Bash"}
				if _, err := p.dispatchHook(h, p.getenv, kind, a, task.ID, data, nil, true); err != nil {
					t.Fatal(err)
				}

				events, err := p.Log.ReadAll()
				if err != nil {
					t.Fatal(err)
				}
				if tc.wantPID == 0 {
					if len(events) != len(before) {
						t.Fatalf("the log gained %d events, want none", len(events)-len(before))
					}
					return
				}
				if len(events) == len(before) {
					t.Fatal("the log gained no event")
				}
				if kind != harness.HookSessionStart {
					return
				}
				var d SessionStarted
				if err := events[len(events)-1].DecodeData(&d); err != nil {
					t.Fatal(err)
				}
				if d.PID != tc.wantPID {
					t.Errorf("session.started pid = %d, want %d", d.PID, tc.wantPID)
				}
			})
		}
	}
}
