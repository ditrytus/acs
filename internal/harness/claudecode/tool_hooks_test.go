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

func TestToolStartCarriesTheCommandOfAShell(t *testing.T) {
	h := claudeCode{}
	for tool, want := range map[string]string{"Bash": "pkill x", "Monitor": "pkill x", "Write": ""} {
		data, err := h.ParseHook(harness.HookToolStart, []byte(`{"tool_name":"`+tool+`","tool_input":{"command":"pkill x"}}`))
		if err != nil || data.Command != want {
			t.Errorf("ParseHook of %s: command = %q, %v, want %q", tool, data.Command, err, want)
		}
	}
}

func TestRefuseToolCallDeniesThePreToolUse(t *testing.T) {
	out, err := claudeCode{}.RefuseToolCall("no")
	want := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"no"}}`
	if err != nil || string(out) != want {
		t.Errorf("RefuseToolCall = %s, %v, want %s", out, err, want)
	}
}

func TestToolHooksNameTheSubagentThatMakesTheCall(t *testing.T) {
	h := claudeCode{}
	for _, kind := range []harness.HookKind{harness.HookToolStart, harness.HookToolUse, harness.HookToolFailure} {
		for input, want := range map[string]string{`{"tool_name":"Bash","agent_id":"a1","agent_type":"general-purpose"}`: "a1", `{"tool_name":"Bash"}`: ""} {
			data, err := h.ParseHook(kind, []byte(input))
			if err != nil || data.SubagentID != want {
				t.Errorf("ParseHook(%s, %s) subagent = %q, %v, want %q", kind, input, data.SubagentID, err, want)
			}
		}
	}
}
