package board

import (
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// TestNeedsYouViewMatchesTheMarkdown builds the same scenario as
// [TestNeedsYouGoldenFile] and checks that [Project.NeedsYouView] carries
// the same facts, in the same order, as the markdown [Project.needsYou]
// renders for it.
func TestNeedsYouViewMatchesTheMarkdown(t *testing.T) {
	t.Parallel()
	p := newYamlProject(t, needsYouTestProfile)
	fixed := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return fixed }

	prop, err := p.CreateTask(human, NewTask{Title: "Write the doc", Type: "feature", Body: "Old summary."})
	if err != nil {
		t.Fatal(err)
	}

	rev := mustCreate(t, p, "Fix the login bug")
	mustMove(t, p, human, rev.ID, "new")
	mustMove(t, p, coordinator, rev.ID, "in-progress")
	mustMove(t, p, coordinator, rev.ID, "review")
	if err := p.NoteTask(developer, rev.ID, "PR https://example.com/acs/pull/1"); err != nil {
		t.Fatal(err)
	}

	ask := mustCreate(t, p, "Pick the auth library")
	mustMove(t, p, human, ask.ID, "new")
	mustMove(t, p, coordinator, ask.ID, "in-progress")
	mustAsk(t, p, coordinator, ask.ID, "Use library A or library B?")

	if err := p.AssumeTask(developer, rev.ID, "assuming the fix needs no migration, because the schema is unchanged"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	md := mustNeedsYou(t, p, s)
	v := mustNeedsYouView(t, p, s)

	if len(v.Needs) != 2 {
		t.Fatalf("Needs = %d entries, want 2 (proposed and review): %+v", len(v.Needs), v.Needs)
	}
	if v.Needs[0].ID != prop.ID || v.Needs[1].ID != rev.ID {
		t.Errorf("Needs order = %s, %s; want %s, %s (priority, then ID)", v.Needs[0].ID, v.Needs[1].ID, prop.ID, rev.ID)
	}
	if v.Needs[0].Excerpt != "Old summary." {
		t.Errorf("Needs[0].Excerpt = %q, want the body excerpt", v.Needs[0].Excerpt)
	}
	if v.Needs[1].Excerpt != "PR https://example.com/acs/pull/1" {
		t.Errorf("Needs[1].Excerpt = %q, want the last note (excerpt: note)", v.Needs[1].Excerpt)
	}
	for _, move := range v.Needs[0].Moves {
		if !strings.Contains(md, move.To) {
			t.Errorf("move to %q is not named in the markdown", move.To)
		}
	}

	if len(v.Questions) != 1 || v.Questions[0].ID != ask.ID || v.Questions[0].Question != "Use library A or library B?" {
		t.Errorf("Questions = %+v, want one entry for %s", v.Questions, ask.ID)
	}
	if !strings.Contains(md, v.Questions[0].Question) {
		t.Error("the question text is not in the markdown")
	}

	if len(v.Assumptions) != 1 || v.Assumptions[0].ID != rev.ID {
		t.Errorf("Assumptions = %+v, want one open assumption on %s", v.Assumptions, rev.ID)
	}
	if !strings.Contains(md, v.Assumptions[0].Text) {
		t.Error("the assumption text is not in the markdown")
	}
}

// TestNeedsYouViewWaiting checks that a task whose session waits for input
// in its own window shows up in Waiting while the wait stands, and drops
// out once a later event on the same session clears it ([Task.clearWaiting],
// [render.go]'s own waitsFor): a category the markdown "Needs you" section
// does not render at all, since [Project.needsYou] never had to before the
// dashboard needed it (ACS-74).
func TestNeedsYouViewWaiting(t *testing.T) {
	t.Parallel()
	p := newYamlProject(t, needsYouTestProfile)

	task := mustCreate(t, p, "Build the parser")
	mustMove(t, p, human, task.ID, "new")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustNeedsYouView(t, p, s)
	if len(v.Waiting) != 1 || v.Waiting[0].ID != task.ID {
		t.Fatalf("Waiting = %+v, want one entry for %s", v.Waiting, task.ID)
	}
	if v.Waiting[0].Agent != developer.Name || v.Waiting[0].Message != "Claude needs your permission" {
		t.Errorf("Waiting[0] = %+v, want agent %s and the wait message", v.Waiting[0], developer.Name)
	}

	if err := p.NoteTask(developer, task.ID, "still working on it"); err != nil {
		t.Fatal(err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	v = mustNeedsYouView(t, p, s)
	if len(v.Waiting) != 0 {
		t.Errorf("Waiting = %+v, want none once a later event clears the wait", v.Waiting)
	}
}

// TestNeedsYouViewUnwatched checks the Unwatched list against the same
// scenario [TestNeedsYouShowsAnUnwatchedLineUntilALaterWaitClearsIt] drives
// through the hook and wait plumbing.
func TestNeedsYouViewUnwatched(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", sessionOf(t))
	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, sessionOf(t), false, false))); err != nil {
		t.Fatal(err)
	}
	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, sessionOf(t), true, false))); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustNeedsYouView(t, p, s)
	if len(v.Unwatched) != 1 || v.Unwatched[0].Agent != "coordinator" {
		t.Fatalf("Unwatched = %+v, want one entry for coordinator", v.Unwatched)
	}

	stop, err := p.RecordWait(Actor{Name: "coordinator", Session: "s-watch-7"})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	v = mustNeedsYouView(t, p, s)
	if len(v.Unwatched) != 0 {
		t.Errorf("Unwatched = %+v, want none once a wait is live again", v.Unwatched)
	}
}
