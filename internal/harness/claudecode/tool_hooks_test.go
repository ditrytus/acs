package claudecode

import (
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestToolHooksNameTheToolAndItsEvent(t *testing.T) {
	for kind, event := range map[harness.HookKind]string{
		harness.HookToolStart:   "PreToolUse",
		harness.HookToolUse:     "PostToolUse",
		harness.HookToolFailure: "PostToolUseFailure",
	} {
		h := claudeCode{}
		if dir, err := h.HookDir(kind); err != nil || dir != event {
			t.Errorf("HookDir(%s) = %q, %v, want %s", kind, dir, err, event)
		}
		data, err := h.ParseHook(kind, []byte(`{"session_id":"s","tool_name":"Bash"}`))
		if err != nil || data.ToolName != "Bash" {
			t.Errorf("ParseHook(%s) tool = %q, %v, want Bash", kind, data.ToolName, err)
		}
	}
}
