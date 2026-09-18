package claudecode

import (
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestRegistersItselfAsTheDefault(t *testing.T) {
	h, err := harness.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if h.Name() != Name {
		t.Errorf("the default harness is %q, want %q", h.Name(), Name)
	}
}

func argv(a []harness.Arg) []string {
	out := make([]string, len(a))
	for i, w := range a {
		out[i] = w.Value
	}
	return out
}

func TestLaunchIncludesTheModelWhenItIsSet(t *testing.T) {
	h := New()
	got, err := h.Launch(harness.LaunchPlan{
		SessionName:    "acs-test-T-1-developer",
		Model:          "sonnet",
		PermissionMode: "auto",
		PromptFile:     "/prompts/x.md",
		Message:        "start here",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"claude", "--name", "acs-test-T-1-developer", "--model", "sonnet",
		"--permission-mode", "auto", "--append-system-prompt-file", "/prompts/x.md", "start here"}
	if !slices.Equal(argv(got), want) {
		t.Errorf("argv = %v, want %v", argv(got), want)
	}
	for _, flag := range []string{"claude", "--name", "--model", "--permission-mode", "--append-system-prompt-file"} {
		if i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == flag }); i < 0 || !got[i].Literal {
			t.Errorf("%q must be a literal word", flag)
		}
	}
	if i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == "sonnet" }); i < 0 || got[i].Literal {
		t.Error("the model value must not be a literal word")
	}
}

func TestLaunchOmitsTheModelWhenItIsEmpty(t *testing.T) {
	got, err := New().Launch(harness.LaunchPlan{SessionName: "s", PermissionMode: "auto", PromptFile: "p", Message: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(argv(got), "--model") {
		t.Errorf("argv = %v, want no --model flag", argv(got))
	}
}

func TestValidatePermissionMode(t *testing.T) {
	h := New()
	if err := h.ValidatePermissionMode("auto"); err != nil {
		t.Errorf("auto must be valid: %v", err)
	}
	if err := h.ValidatePermissionMode("not-a-mode"); err == nil || !strings.Contains(err.Error(), "not known") {
		t.Errorf("err = %v, want it to say the mode is not known", err)
	}
}

func TestDefaultPermissionModeIsAuto(t *testing.T) {
	if got := New().DefaultPermissionMode(); got != "auto" {
		t.Errorf("DefaultPermissionMode() = %q, want %q", got, "auto")
	}
}

func TestDetectSession(t *testing.T) {
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	h := New()

	if _, found := h.DetectSession(env(nil)); found {
		t.Error("an empty environment must not be detected as a session")
	}
	id, found := h.DetectSession(env(map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-1"}))
	if !found || id != "s-1" {
		t.Errorf("DetectSession = %q, %v, want %q, true", id, found, "s-1")
	}
}
