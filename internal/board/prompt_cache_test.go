package board

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

const promptCacheProfileYAML = `
profile: prompt-cache-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
  reviewer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer}
      review:      {category: active, owner: reviewer}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: review, restrict: developer}
      - {from: review, to: done, restrict: reviewer}
`

func TestTaskViewComposesEachRoleOnceAcrossTasks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeText(t, path, promptCacheProfileYAML)
	writeText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeText(t, filepath.Join(dir, "agents", "reviewer.md"), "reviewer prose\n")
	setup := newProject(t, path)

	reviewer := Actor{Name: "reviewer", Session: "sess-r"}
	spawn := func(a Actor, id string) {
		s, err := setup.State()
		if err != nil {
			t.Fatal(err)
		}
		b := &fakeBackend{name: "fake", startRef: "workspace:1"}
		if _, err := setup.Spawn(context.Background(), a, b, s.Tasks[id], t.TempDir(), "", false); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for range 3 {
		task := mustCreate(t, setup, "work")
		mustMove(t, setup, coordinator, task.ID, "in-progress")
		spawn(developer, task.ID)
		mustMove(t, setup, developer, task.ID, "review")
		spawn(reviewer, task.ID)
		mustMove(t, setup, reviewer, task.ID, "done")
		ids = append(ids, task.ID)
	}

	p, err := Load(setup.Root)
	if err != nil {
		t.Fatal(err)
	}
	composed := map[string]int{}
	p.onCompose = func(role string) { composed[role]++ }

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		v := unwrap(p.TaskView(s, s.Tasks[id], nil))
		if len(v.Sessions) != 2 {
			t.Fatalf("%s: Sessions = %+v, want two", id, v.Sessions)
		}
		for _, sv := range v.Sessions {
			if sv.Prompt != PromptCurrent {
				t.Errorf("%s %s: Prompt = %q, want %q", id, sv.Agent, sv.Prompt, PromptCurrent)
			}
		}
	}
	if composed["developer"] != 1 || composed["reviewer"] != 1 {
		t.Errorf("compositions = %v, want developer 1 and reviewer 1", composed)
	}
}

// A long-lived process polls many times; a prose file can change between two
// polls, and a spawn that a trigger starts must hand over the new prose.
func TestPollComposesFromTheCurrentProse(t *testing.T) {
	t.Parallel()
	p, dir := stalePromptProject(t)
	prompt := func() string {
		c, err := p.ComposePrompt("developer", "in-progress", nil)
		if err != nil {
			t.Fatal(err)
		}
		return c.Text
	}
	if got := prompt(); !strings.Contains(got, "note v1") {
		t.Fatalf("prompt = %q, want note v1", got)
	}
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2\n")
	if _, err := p.Poll(); err != nil {
		t.Fatal(err)
	}
	if got := prompt(); !strings.Contains(got, "note v2") {
		t.Errorf("prompt after a poll = %q, want note v2", got)
	}
}
