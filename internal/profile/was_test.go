package profile

import (
	"strings"
	"testing"
)

func twoWorkflows(wasA, wasB string) *Profile {
	wf := func(was string) *Workflow {
		w := &Workflow{Initial: "a", Statuses: map[string]Status{"a": {Category: CategoryTodo}}}
		if was != "" {
			w.Was = []string{was}
		}
		return w
	}
	return &Profile{Workflows: map[string]*Workflow{"one": wf(wasA), "two": wf(wasB)}}
}

func TestCurrentWorkflow(t *testing.T) {
	p := twoWorkflows("old", "")
	for name, want := range map[string]string{"one": "one", "two": "two", "old": "one"} {
		if got, ok := p.CurrentWorkflow(name); !ok || got != want {
			t.Errorf("CurrentWorkflow(%q) = %q, %v; want %q", name, got, ok, want)
		}
	}
	if _, ok := p.CurrentWorkflow("nope"); ok {
		t.Error("an unknown name must not resolve")
	}
}

func TestValidateRefusesAFormerNameThatIsLive(t *testing.T) {
	err := twoWorkflows("two", "").Validate()
	if err == nil || !strings.Contains(err.Error(), `workflows.one: was "two", which is also the name of a live workflow`) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateRefusesAFormerNameClaimedTwice(t *testing.T) {
	err := twoWorkflows("old", "old").Validate()
	if err == nil || !strings.Contains(err.Error(), `workflows.two: was "old", which workflow one also claims`) {
		t.Fatalf("err = %v", err)
	}
}
