package board

import (
	"os"
	"path/filepath"
	"testing"
)

// checkExtendsParentYAML is a small workflow, in the current, named
// transitions: map form (not the deprecated list [checkProfileYAML] uses),
// with one transition a check validator guards.
const checkExtendsParentYAML = `
profile: parent
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: [coordinator, human], validate: [check: ok.sh]}
`

// TestCheckCommandScriptFromAParentProfileResolvesInTheParentsDirectory
// proves that a check validator a child profile inherits unchanged keeps
// finding its script beside the parent, not the child: the two profiles
// live in different directories, and the child's own file never mentions
// the transition's validate: at all.
func TestCheckCommandScriptFromAParentProfileResolvesInTheParentsDirectory(t *testing.T) {
	t.Parallel()
	parentDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(parentDir, "ok.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parentDir, "profile.yaml"), []byte(checkExtendsParentYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	childDir := t.TempDir()
	childPath := filepath.Join(childDir, "profile.yaml")
	if err := os.WriteFile(childPath, []byte("extends: "+filepath.Join(parentDir, "profile.yaml")+"\nprofile: child\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := newProject(t, childPath)
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}
