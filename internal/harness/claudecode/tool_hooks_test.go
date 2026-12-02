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
		data, err := h.ParseHook(kind, []byte(`{"session_id":"s","tool_name":"Bash","tool_use_id":"toolu_1"}`))
		if err != nil || data.ToolName != "Bash" || data.ToolUseID != "toolu_1" {
			t.Errorf("ParseHook(%s) tool = %q call = %q, %v, want Bash toolu_1", kind, data.ToolName, data.ToolUseID, err)
		}
	}
}
