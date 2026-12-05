package claudecode

import (
	"encoding/json"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestParseHookTurnStartOrigin(t *testing.T) {
	tests := []struct {
		name   string
		prompt string
		want   harness.TurnOrigin
	}{
		{"the end of a background command", "<task-notification>\n<task-id>b8do148h4</task-id>\n<tool-use-id>t</tool-use-id>", harness.OriginBackground},
		{"an event of a monitor", "<task-notification>\n<task-id>bb7d8bfan</task-id>\n<summary>Monitor event</summary>", harness.OriginBackground},
		{"the hand-back of a subagent", "<agent-message from=\"a8c0e3be2734ab28e\">\n[Subagent hand-back] The text below", harness.OriginBackground},
		{"a message of another agent", "<agent-message from=\"peer\">\nplease look", harness.OriginUnknown},
		{"a hand-back mark later in a message", "<agent-message from=\"peer\">\nsee:\n[Subagent hand-back]", harness.OriginUnknown},
		{"a typed prompt", "read the board", harness.OriginUnknown},
		{"a mark that is not at the start", "what is <task-notification>?", harness.OriginUnknown},
		{"an empty prompt", "", harness.OriginUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := json.Marshal(map[string]string{"session_id": "s", "prompt": tt.prompt})
			if err != nil {
				t.Fatal(err)
			}
			data, err := claudeCode{}.ParseHook(harness.HookTurnStart, input)
			if err != nil {
				t.Fatal(err)
			}
			if data.Origin != tt.want {
				t.Errorf("origin = %q, want %q", data.Origin, tt.want)
			}
		})
	}
}
