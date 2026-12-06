package board

import (
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

func mustTaskView(t *testing.T, p *Project, s *State, task *Task, a *Actor) TaskView {
	t.Helper()
	v, err := p.TaskView(s, task, a)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustRenderState(t *testing.T, p *Project, s *State) string {
	t.Helper()
	out, err := p.RenderState(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustFactsRead(t *testing.T, r *FactsReader, p *Project, s *State) map[string]string {
	t.Helper()
	out, err := r.Read(p, s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustSessionViews(t *testing.T, p *Project, task *Task) []SessionView {
	t.Helper()
	v, err := p.SessionViews(task)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustNeedsYouView(t *testing.T, p *Project, s *State) NeedsYouView {
	t.Helper()
	v, err := p.NeedsYouView(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustNeedsYou(t *testing.T, p *Project, s *State) string {
	t.Helper()
	out, err := p.needsYou(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustAdoptedVersion(t *testing.T, s *State) string {
	t.Helper()
	v, err := s.AdoptedVersion()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustAskSequence(t *testing.T, task *Task) int {
	t.Helper()
	n, err := task.AskSequence()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func mustBackground(t *testing.T, p *Project, s *State, now time.Time) []StaleView {
	t.Helper()
	out, err := p.Background(s, now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustStale(t *testing.T, p *Project, s *State, now time.Time) ([]StaleView, time.Time) {
	t.Helper()
	stale, next, err := p.Stale(s, now)
	if err != nil {
		t.Fatal(err)
	}
	return stale, next
}

func mustWorkflowCounts(t *testing.T, p *Project, s *State) map[string]WorkflowCounts {
	t.Helper()
	out, err := p.WorkflowCounts(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustProjectSessions(t *testing.T, p *Project, s *State) []SessionView {
	t.Helper()
	out, err := p.ProjectSessions(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustLiveSessionProcesses(t *testing.T, p *Project, s *State) []SessionProcess {
	t.Helper()
	out, err := p.LiveSessionProcesses(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustUnwatchedSince(t *testing.T, p *Project, s *State) map[string]time.Time {
	t.Helper()
	out, err := p.unwatchedSince(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustSessionViewsOf(t *testing.T, task *Task) []SessionView {
	t.Helper()
	v, err := sessionViews(task)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustLiveSessionRefs(t *testing.T, s *State, backend string, now time.Time) []string {
	t.Helper()
	out, err := liveSessionRefs(s, backend, now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustGroupPlan(t *testing.T, p *Project, b Backend, s *State) (group, anchor string, members []string) {
	t.Helper()
	group, anchor, members, err := p.groupPlan(b, s)
	if err != nil {
		t.Fatal(err)
	}
	return group, anchor, members
}

func mustClassify(t *testing.T, p *Project, s *State, e eventlog.Event, caller string) bool {
	t.Helper()
	waking, err := p.classifyEvent(s, e, caller)
	if err != nil {
		t.Fatal(err)
	}
	return waking
}

func mustStoppedIsWaking(t *testing.T, p *Project, s *State, e eventlog.Event) bool {
	t.Helper()
	waking, err := p.stoppedIsWaking(s, e)
	if err != nil {
		t.Fatal(err)
	}
	return waking
}
