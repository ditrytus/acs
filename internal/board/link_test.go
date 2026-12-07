package board

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestLinkTaskRecordsAndReplaces(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if err := p.LinkTask(developer, task.ID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Links["pr"]; got != "https://example.com/pr/1" {
		t.Errorf("Links[pr] = %q", got)
	}

	// A later link of the same kind replaces the earlier one.
	if err := p.LinkTask(developer, task.ID, "pr", "https://example.com/pr/2"); err != nil {
		t.Fatal(err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Links["pr"]; got != "https://example.com/pr/2" {
		t.Errorf("Links[pr] = %q, want the later link", got)
	}
}

func TestLinkTaskValidatesKindAndURL(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	for _, kind := range []string{"PR", "1pr", "pr kind", ""} {
		if err := p.LinkTask(developer, task.ID, kind, "https://example.com"); err == nil {
			t.Errorf("kind %q must be refused", kind)
		}
	}
	if err := p.LinkTask(developer, task.ID, "pr", "  "); err == nil {
		t.Error("an empty URL must be refused")
	}
	if err := p.LinkTask(developer, "T-9", "pr", "https://example.com"); err == nil {
		t.Error("linking a task that does not exist must be an error")
	}
}

func TestLinkIsNotAContentEventForApprovals(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	architect := Actor{Name: "architect"}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.LinkTask(architect, task.ID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("a link must not make the approval stale: %v", err)
	}
}

func TestDescribeShowsALink(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskLinked, "T-1", TaskLinked{Kind: "pr", URL: "https://example.com/pr/1"})
	e.Actor = "developer"
	if d := Describe(e); !strings.Contains(d, "linked **T-1** pr: https://example.com/pr/1") {
		t.Errorf("Describe = %q", d)
	}
}

func TestRenderShowsLinksInTheTable(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(developer, task.ID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := unwrap(p.RenderState(s))
	if !strings.Contains(out, "pr: https://example.com/pr/1") {
		t.Errorf("the board table has no link:\n%s", out)
	}
}
