package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// needsYouTestProfile has the shapes that "Needs you" must render: a
// status owned by human with excerpt: body, one with excerpt: note, one
// with no needs: line, and a decision interrupt.
const needsYouTestProfile = `
profile: needsyou
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      proposed:          {category: todo,   owner: human, excerpt: body,
                           needs: "Read the header. Accept the proposal, or send it back with a note that says what to change."}
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: coordinator}
      review:            {category: active, owner: human, excerpt: note,
                           needs: "Review the PR and merge it. Then accept the task, or send it back with a note."}
      blocked:           {category: frozen, owner: human}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: proposed, to: new, restrict: human}
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: new, to: blocked, restrict: coordinator}
      - {from: blocked, to: new, restrict: [coordinator, human]}
      - {from: in-progress, to: review, restrict: coordinator}
      - {from: review, to: done, restrict: human}
      - {from: review, to: in-progress, restrict: human}
`

// newYamlProject makes a project in a temporary directory with the profile
// text yaml.
func newYamlProject(t *testing.T, yaml string) *Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

// needsYouSection extracts the "Needs you" section from a rendered board,
// up to (not including) the next "## " heading.
func needsYouSection(t *testing.T, board string) string {
	t.Helper()
	start := strings.Index(board, "## Needs you")
	if start < 0 {
		t.Fatal("the board has no Needs you section")
	}
	rest := board[start:]
	if end := strings.Index(rest[len("## Needs you"):], "\n## "); end >= 0 {
		return rest[:len("## Needs you")+end+1]
	}
	return rest
}

func TestNeedsYouGoldenFile(t *testing.T) {
	t.Parallel()
	p := newYamlProject(t, needsYouTestProfile)
	fixed := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return fixed }

	prop, err := p.CreateTask(human, NewTask{Title: "Write the doc", Type: "feature", Body: "Old summary."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(human, Edit{ID: prop.ID, Body: "New summary that explains the proposal.", SetBody: true}); err != nil {
		t.Fatal(err)
	}

	rev := mustCreate(t, p, "Fix the login bug")
	mustMove(t, p, human, rev.ID, "new")
	mustMove(t, p, coordinator, rev.ID, "in-progress")
	mustMove(t, p, coordinator, rev.ID, "review")
	if err := p.NoteTask(developer, rev.ID, "PR https://example.com/acs/pull/1"); err != nil {
		t.Fatal(err)
	}

	blk := mustCreate(t, p, "Investigate the flaky test")
	mustMove(t, p, human, blk.ID, "new")
	if _, err := p.MoveTask(coordinator, Move{ID: blk.ID, To: "blocked", Note: "the CI account needs a token"}); err != nil {
		t.Fatal(err)
	}

	ask := mustCreate(t, p, "Pick the auth library")
	mustMove(t, p, human, ask.ID, "new")
	mustMove(t, p, coordinator, ask.ID, "in-progress")
	mustAsk(t, p, coordinator, ask.ID, "Use library A or library B?")

	if err := assumeTask(p, developer, "", rev.ID, "assuming the fix needs no migration, because the schema is unchanged"); err != nil {
		t.Fatal(err)
	}

	acked := mustCreate(t, p, "Rename the config key")
	mustMove(t, p, human, acked.ID, "new")
	if err := assumeTask(p, developer, "", acked.ID, "assuming the old key still works for a release, because nothing said otherwise"); err != nil {
		t.Fatal(err)
	}
	s0, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := ackTask(p, human, acked.ID, []int{s0.Tasks[acked.ID].OpenItems()[0].Seq}); err != nil {
		t.Fatal(err)
	}

	done := mustCreate(t, p, "Bump the dependency")
	mustMove(t, p, human, done.ID, "new")
	mustMove(t, p, coordinator, done.ID, "in-progress")
	mustMove(t, p, coordinator, done.ID, "review")
	mustMove(t, p, human, done.ID, "done")
	if err := assumeTask(p, developer, "", done.ID, "assuming the rollout needs no profile change, because none is named"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := unwrap(p.RenderState(s))
	got := strings.ReplaceAll(needsYouSection(t, out), p.Root, "<root>")

	golden := filepath.Join("testdata", "needs_you.golden.md")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("Needs you section differs from %s:\n%s", golden, got)
	}
}

func TestNeedsYouListsARefusedTransitionWithItsReason(t *testing.T) {
	t.Parallel()
	const blockedTransitionProfile = `
profile: blockedtransition
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: human}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: human, validate: [blockers: done]}
`
	p := newYamlProject(t, blockedTransitionProfile)
	blocker := mustCreate(t, p, "the blocker")
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", BlockedBy: []string{blocker.ID}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := unwrap(p.RenderState(s))
	want := fmt.Sprintf("- new-to-done: `acs move %s done` — not now: blocker %s is not done", task.ID, blocker.ID)
	if !strings.Contains(out, want) {
		t.Errorf("the board has no %q:\n%s", want, out)
	}
}

func TestNeedsYouCutsALongBodyExcerpt(t *testing.T) {
	t.Parallel()
	const bodyExcerptProfile = `
profile: bodyexcerpt
task_types: {feature: w}
workflows:
  w:
    statuses:
      proposed: {category: todo, owner: human, excerpt: body}
      done:     {category: done, final: true}
    transitions:
      - {from: proposed, to: done, restrict: human}
`
	p := newYamlProject(t, bodyExcerptProfile)
	var lines []string
	for i := 1; i <= 10; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	body := strings.Join(lines, "\n") + "\n\nsecond paragraph, never shown"
	task, err := p.CreateTask(human, NewTask{Title: "x", Type: "feature", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := unwrap(p.RenderState(s))
	_ = task
	for i := 1; i <= excerptMaxLines; i++ {
		want := fmt.Sprintf("> line %d", i)
		if !strings.Contains(out, want) {
			t.Errorf("the board has no %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "line 9") || strings.Contains(out, "line 10") {
		t.Error("a body of more than 8 lines must be cut at 8")
	}
	if strings.Contains(out, "second paragraph") {
		t.Error("the excerpt must stop at the first paragraph")
	}
	if !strings.Contains(out, "…") {
		t.Error("a cut excerpt must carry a mark")
	}
}
