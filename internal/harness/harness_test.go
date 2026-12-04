package harness

import (
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/promptkind"
)

type stubHarness struct{ name, session string }

func (s stubHarness) Name() string                           { return s.name }
func (stubHarness) Launch(LaunchPlan) ([]Arg, error)         { return nil, nil }
func (stubHarness) Resume(LaunchPlan, string) ([]Arg, error) { return nil, nil }
func (stubHarness) ValidateModel(string) error               { return nil }
func (stubHarness) PermissionModes() []string                { return nil }
func (stubHarness) DefaultPermissionMode() string            { return "" }
func (stubHarness) ValidatePermissionMode(string) error      { return nil }
func (s stubHarness) DetectSession(getenv func(string) string) (string, bool) {
	if getenv(s.name+"_SESSION") == "" {
		return "", false
	}
	return s.session, true
}
func (stubHarness) HookDir(kind HookKind) (string, error)               { return string(kind), nil }
func (stubHarness) HookScriptName() string                              { return "50-acs.sh" }
func (stubHarness) DefaultHookDir() (string, error)                     { return "", nil }
func (stubHarness) HookScript(HookKind) ([]byte, error)                 { return nil, nil }
func (stubHarness) IsHookScript([]byte) bool                            { return false }
func (stubHarness) ParseHook(HookKind, []byte) (HookData, error)        { return HookData{}, nil }
func (stubHarness) PromptSection(promptkind.Kind, bool) (string, error) { return "", nil }
func (stubHarness) HasQuestionTool() bool                               { return false }
func (stubHarness) FindProcess([]Process) (int, bool)                   { return 0, false }
func (stubHarness) IsSessionProcess(Process, string) bool               { return false }
func (stubHarness) RefuseStop(stdin []byte, reason string) ([]byte, bool, error) {
	return nil, false, nil
}
func (stubHarness) CompactAtEnv(int) (string, string, bool) { return "", "", false }

func TestGetUnknownNameListsTheKnownNames(t *testing.T) {
	Register("harness-test-a", stubHarness{name: "harness-test-a"})
	Register("harness-test-b", stubHarness{name: "harness-test-b"})

	_, err := Get("not-a-harness")
	if err == nil || !strings.Contains(err.Error(), "harness-test-a") || !strings.Contains(err.Error(), "harness-test-b") {
		t.Errorf("err = %v, want it to list the known names", err)
	}
}

func TestSetDefaultResolvesAnEmptyName(t *testing.T) {
	SetDefault("harness-test-default", stubHarness{name: "harness-test-default"})
	h, err := Get("")
	if err != nil || h.Name() != "harness-test-default" {
		t.Errorf("Get(\"\") = %v, %v, want the default", h, err)
	}
}

func TestNamesIsSorted(t *testing.T) {
	Register("harness-test-z", stubHarness{name: "harness-test-z"})
	Register("harness-test-a", stubHarness{name: "harness-test-a"})
	names := Names()
	if !slices.IsSorted(names) {
		t.Errorf("Names() = %v, want it sorted", names)
	}
}

func TestDetectAsksEveryRegisteredHarness(t *testing.T) {
	Register("harness-test-detect", stubHarness{name: "harness-test-detect", session: "d-1"})
	getenv := func(k string) string {
		if k == "harness-test-detect_SESSION" {
			return "1"
		}
		return ""
	}

	h, id, found := Detect(getenv)
	if !found || id != "d-1" || h.Name() != "harness-test-detect" {
		t.Errorf("Detect = %v, %q, %v", h, id, found)
	}

	if _, _, found := Detect(func(string) string { return "" }); found {
		t.Error("an empty environment must not be detected")
	}
}

func (stubHarness) RefuseToolCall(string) ([]byte, error) {
	return nil, ErrToolRefusalNotSupported
}
