package main

import (
	"os"
	"path/filepath"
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
      done:        {category: done,   final: true}
    transitions:
      start:  {from: new,         to: in-progress, restrict: human}
      finish: {from: in-progress, to: done,        restrict: human}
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

func TestLimitsListsTheNamedLimitsThenTheAgentLimits(t *testing.T) {
	p, root := limitsCommandProject(t, limitsCommandProfile+`
agents:
  coordinator: {model: opus, limit: 1}
  developer:   {model: sonnet, limit: 3}
limits:
  zeta:
    max: 5
    statuses:
      delivery: [in-progress]
`)
	human := board.Actor{Name: "human"}
	var ids []string
	for _, title := range []string{"a", "b"} {
		task, err := p.CreateTask(human, board.NewTask{Title: title, Type: "feature"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.MoveTask(human, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.ID)
	}

	want := "zeta         2 of 5  " + ids[0] + " " + ids[1] + "\n" +
		"coordinator  0 of 1\n" +
		"developer    2 of 3  " + ids[0] + " " + ids[1] + "\n"
	if got := limitsOutput(t, root); got != want {
		t.Errorf("acs limits =\n%s\nwant\n%s", got, want)
	}
}
