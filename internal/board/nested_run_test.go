package board

import (
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// TestANestedHarnessRunIsToldFromTheSessionsOwnHooks proves the three cases
// of [Project.nestedRun] and [Project.harnessPID]: a hook whose nearest
// harness ancestor is not the process ACS_HARNESS_PID names is nested; one
// whose ancestor is that process, or that has no ancestor, is not.
func TestANestedHarnessRunIsToldFromTheSessionsOwnHooks(t *testing.T) {
	sh := harness.Process{PID: 900, Args: "sh -c hook"}
	claude := func(pid int) harness.Process { return harness.Process{PID: pid, Args: "claude -p ok"} }
	tests := []struct {
		name       string
		ancestors  []harness.Process
		env        string
		wantNested bool
		wantPID    int
		wantOK     bool
	}{
		{"nested: the ancestor is not the variable's process", []harness.Process{sh, claude(200)}, "100", true, 200, true},
		{"own: the ancestor is the variable's process", []harness.Process{sh, claude(100)}, "100", false, 100, true},
		{"own: no variable", []harness.Process{sh, claude(100)}, "", false, 100, true},
		{"unknown: no ancestor, the variable decides", []harness.Process{sh}, "100", false, 100, true},
		{"unknown: no ancestor, no variable", []harness.Process{sh}, "", false, 0, false},
		{"the variable names a process that is gone", []harness.Process{sh, claude(200)}, "999", false, 200, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := personal(t)
			started := time.Now().Add(-time.Hour)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{100: started, 200: started})
			p.getenv = func(k string) string {
				if k == HarnessPIDEnv {
					return tc.env
				}
				return ""
			}
			p.ancestorsFunc = func() ([]harness.Process, error) { return tc.ancestors, nil }

			own, outer, nested := p.nestedRun("developer")
			if nested != tc.wantNested {
				t.Errorf("nestedRun = (%d, %d, %v), want nested %v", own, outer, nested, tc.wantNested)
			}
			if nested {
				if own != 200 || outer != 100 {
					t.Errorf("nestedRun pids = (%d, %d), want (200, 100)", own, outer)
				}
				return
			}
			if pid, ok := p.harnessPID("developer"); pid != tc.wantPID || ok != tc.wantOK {
				t.Errorf("harnessPID = (%d, %v), want (%d, %v)", pid, ok, tc.wantPID, tc.wantOK)
			}
		})
	}
}
