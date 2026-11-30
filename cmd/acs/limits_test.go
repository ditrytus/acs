package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

const limitsCommandProfile = `
profile: limitscmd
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer}
      waiting:     {category: frozen, owner: human}
      done:        {category: done,   final: true}
    transitions:
      start:  {from: new,         to: in-progress, restrict: human}
      finish: {from: in-progress, to: done,        restrict: human}
      park:   {from: new,         to: waiting,     restrict: human}
`

func limitsCommandProject(t *testing.T, profile string) (*board.Project, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "limitscmd", Prefix: "L", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func limitsOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := captureStdout(t, func() error { return runLimits(root, args) })
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLimitsWithNoLimit(t *testing.T) {
	_, root := limitsCommandProject(t, limitsCommandProfile+`
agents:
  coordinator: {model: opus}
  developer:   {model: sonnet}
`)
	if got := limitsOutput(t, root); got != "no limits\n" {
		t.Errorf("acs limits = %q, want %q", got, "no limits\n")
	}
	if got := limitsOutput(t, root, "-o", "json"); got != "[]\n" {
		t.Errorf("acs limits -o json = %q, want an empty list", got)
	}
}

// twoKindsOfLimit makes a project with a named limit of the same name as an
// agent type, an agent limit with no task between two limits that have tasks,
// and counts of one and two digits.
func twoKindsOfLimit(t *testing.T) (root string, ids []string) {
	t.Helper()
	p, root := limitsCommandProject(t, limitsCommandProfile+`
agents:
  coordinator: {model: opus, limit: 1}
  developer:   {model: sonnet, limit: 12}
limits:
  developer:
    max: 12
    statuses:
      delivery: [in-progress, waiting]
`)
	human := board.Actor{Name: "human"}
	for i := range 10 {
		task, err := p.CreateTask(human, board.NewTask{Title: fmt.Sprintf("task %d", i), Type: "feature"})
		if err != nil {
			t.Fatal(err)
		}
		to := "waiting"
		if i == 0 {
			to = "in-progress"
		}
		if _, err := p.MoveTask(human, board.Move{ID: task.ID, To: to}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.ID)
	}
	return root, ids
}

func TestLimitsListsTheNamedLimitsThenTheAgentLimits(t *testing.T) {
	root, ids := twoKindsOfLimit(t)
	want := "developer    10 of 12  " + strings.Join(ids, " ") + "\n" +
		"coordinator  0 of 1\n" +
		"developer    1 of 12   " + ids[0] + "\n"
	if got := limitsOutput(t, root); got != want {
		t.Errorf("acs limits =\n%s\nwant\n%s", got, want)
	}
}

func TestLimitsJSONSaysTheKindOfEachLimit(t *testing.T) {
	root, _ := twoKindsOfLimit(t)
	var got []struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal([]byte(limitsOutput(t, root, "-o", "json")), &got); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, l := range got {
		kinds = append(kinds, l.Kind+" "+l.Name)
	}
	want := []string{"limit developer", "agent coordinator", "agent developer"}
	if !slices.Equal(kinds, want) {
		t.Errorf("acs limits -o json gives %q, want %q", kinds, want)
	}
}
