package board

import (
	"os"
	"path/filepath"
	"testing"
)

func writeDescribedProfile(t *testing.T, path, description string) {
	t.Helper()
	writeProfileWith(t, path, description, false)
}

// writeProfileWith writes the described profile. With withExtra it also has
// the workflow "extra", for the task type "extra".
func writeProfileWith(t *testing.T, path, description string, withExtra bool) {
	t.Helper()
	types, extra := "{feature: delivery}", ""
	if withExtra {
		types = "{feature: delivery, extra: extra}"
		extra = workflowText("extra")
	}
	data := "profile: t\ndescription: " + description + `
agents: {coordinator: {model: opus, watch: true}}
task_types: ` + types + `
workflows:
` + workflowText("delivery") + extra
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func workflowText(name string) string {
	return "  " + name + `:
    initial: draft
    statuses:
      draft: {category: todo, owner: human, needs: "Shape it."}
      done:  {category: done, final: true}
    transitions:
      drop: {from: draft, to: done, restrict: human}
`
}

func describedProject(t *testing.T) (*Project, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	writeDescribedProfile(t, path, "one")
	p, err := Init(t.TempDir(), Config{Name: "demo", Prefix: "D", Profile: path, Checkpoint: CheckpointOff, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, path
}

func reloaded(t *testing.T, r *Reloader, p *Project, want string) *Project {
	t.Helper()
	next, err := r.Reload(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := next.Profile.Description; got != want {
		t.Errorf("the profile says %q, want %q", got, want)
	}
	return next
}

func TestReloaderSeesAnEditMadeWhileItLoads(t *testing.T) {
	t.Parallel()
	p, path := describedProject(t)
	r := NewReloader(p)
	writeDescribedProfile(t, path, "second")
	r.load = func(root string) (*Project, error) {
		next, err := Load(root)
		writeDescribedProfile(t, path, "the third")
		return next, err
	}
	p = reloaded(t, r, p, "second")
	r.load = nil

	reloaded(t, r, p, "the third")
}

func TestZeroReloaderLoadsAtTheFirstCall(t *testing.T) {
	t.Parallel()
	p, path := describedProject(t)
	writeDescribedProfile(t, path, "second")
	r := new(Reloader)

	p = reloaded(t, r, p, "second")
	if next := reloaded(t, r, p, "second"); next != p {
		t.Error("a reload with no change loaded the project again")
	}
}
