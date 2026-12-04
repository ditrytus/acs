package claudecode

import (
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestParseHookStopBackgroundWork(t *testing.T) {
	long := strings.Repeat("é", 200)
	tests := []struct {
		name     string
		input    string
		reported bool
		work     []harness.BackgroundWork
	}{
		{
			name: "the four kinds and an unknown one",
			input: `{"background_tasks":[
				{"id":"b8do148h4","type":"shell","status":"running","description":"d","command":"sleep 90 ; echo bg-done"},
				{"id":"bb7d8bfan","type":"monitor","status":"running","description":"three ticks","command":"for i in 1 2 3; do\n  echo $i\ndone"},
				{"id":"a8c0e3be2","type":"subagent","status":"running","description":"Sleep 60 then reply","agent_type":"general-purpose"},
				{"id":"w1","type":"workflow","status":"running","description":"a workflow"}
			],"session_crons":[{"id":"16485c80","schedule":"25 18 4 12 *","recurring":false,"prompt":"reply with the word tick"}]}`,
			reported: true,
			work: []harness.BackgroundWork{
				{Kind: harness.WorkCommand, ID: "b8do148h4", Text: "sleep 90 ; echo bg-done"},
				{Kind: harness.WorkMonitor, ID: "bb7d8bfan", Text: "for i in 1 2 3; do echo $i done"},
				{Kind: harness.WorkSubagent, ID: "a8c0e3be2", Text: "Sleep 60 then reply"},
				{Kind: harness.WorkOther, ID: "w1", Text: "a workflow"},
				{Kind: harness.WorkScheduled, ID: "16485c80", Text: "reply with the word tick", Schedule: "25 18 4 12 *"},
			},
		},
		{name: "empty lists", input: `{"background_tasks":[],"session_crons":[]}`, reported: true},
		{name: "one list only", input: `{"background_tasks":[{"id":"x","type":"shell","command":"` + long + `"}]}`, reported: true,
			work: []harness.BackgroundWork{{Kind: harness.WorkCommand, ID: "x", Text: strings.Repeat("é", harness.WorkTextMax)}}},
		{name: "no field", input: `{}`},
		{name: "null fields", input: `{"background_tasks":null,"session_crons":null}`},
		{name: "a form that is not a list", input: `{"background_tasks":"none","session_crons":{}}`},
	}
	for _, tt := range tests {
		for _, kind := range []harness.HookKind{harness.HookStop, harness.HookStopFailure} {
			data, err := New().ParseHook(kind, []byte(tt.input))
			if err != nil {
				t.Fatalf("%s, %s: %v", tt.name, kind, err)
			}
			if data.BackgroundReported != tt.reported || !slices.Equal(data.Background, tt.work) {
				t.Errorf("%s, %s: reported %v, work %+v; want %v, %+v", tt.name, kind, data.BackgroundReported, data.Background, tt.reported, tt.work)
			}
		}
	}
}
