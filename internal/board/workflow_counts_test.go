package board

import "testing"

// workflowCountsProfile has two workflows, delivery and ops, each with a
// todo, an active (developer-owned), an active (human-owned, "needs"), a
// decision interrupt and a done status — everything
// [TestWorkflowCountsPerWorkflow] needs to put a task of each kind, and a
// Needs you item of each kind, in both.
const workflowCountsProfile = `
profile: workflowcounts
agents:
  coordinator: {model: opus, scope: project, watch: true}
  developer:   {model: sonnet}
task_types: {feature: delivery, chore: ops}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer}
      review:            {category: active, owner: human, needs: "Review the delivery task"}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: review, restrict: developer}
      - {from: review, to: in-progress, restrict: human}
      - {from: review, to: done, restrict: human}
  ops:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer}
      review:            {category: active, owner: human, needs: "Review the ops task"}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: review, restrict: developer}
      - {from: review, to: in-progress, restrict: human}
      - {from: review, to: done, restrict: human}
`

// mustCreateType is [mustCreate], for a task type other than "feature".
func mustCreateType(t *testing.T, p *Project, title, typ string) *Task {
	t.Helper()
	task, err := p.CreateTask(human, NewTask{Title: title, Type: typ})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

// TestWorkflowCountsPerWorkflow is ACS-112's own acceptance criterion 1: a
// fixture with two workflows, tasks in todo, active and done statuses, and
// Needs you items of every kind (waiting, needs, a question and an open
// assumption) in both, checks that [Project.WorkflowCounts] gives the
// right Active and NeedsYou for each workflow, and that an Unwatched entry
// — project-wide, not bound to either workflow — is not counted at all.
func TestWorkflowCountsPerWorkflow(t *testing.T) {
	t.Parallel()
	p := newYamlProject(t, workflowCountsProfile)

	// delivery: a todo task, a waiting task, a needs task, a question, an
	// open assumption on a todo task, and a done task. Active counts the three
	// active-category tasks (waiting, needs, asked). NeedsYou counts the five
	// Needs you entries, two of them for the task that asked in a status of the
	// human.
	mustCreateType(t, p, "delivery: todo", "feature")

	waiting := mustCreateType(t, p, "delivery: waiting", "feature")
	mustMove(t, p, coordinator, waiting.ID, "in-progress")
	mustWait(t, p, developer, waiting.ID, "Claude needs your permission")

	needs := mustCreateType(t, p, "delivery: needs", "feature")
	mustMove(t, p, coordinator, needs.ID, "in-progress")
	mustMove(t, p, developer, needs.ID, "review")

	asked := mustCreateType(t, p, "delivery: asked", "feature")
	mustMove(t, p, coordinator, asked.ID, "in-progress")
	mustMove(t, p, developer, asked.ID, "review")
	mustAsk(t, p, human, asked.ID, "Ship it as is, or wait for the fix?")

	assumed := mustCreateType(t, p, "delivery: assumed", "feature")
	if err := assumeTask(p, developer, "", assumed.ID, "assuming the default config, because none was given"); err != nil {
		t.Fatal(err)
	}

	done := mustCreateType(t, p, "delivery: done", "feature")
	mustMove(t, p, coordinator, done.ID, "in-progress")
	mustMove(t, p, developer, done.ID, "review")
	mustMove(t, p, human, done.ID, "done")

	// ops: one active task with no Needs you item, and one needs task —
	// different numbers than delivery, so a mix-up between the two would
	// show.
	activeOnly := mustCreateType(t, p, "ops: active", "chore")
	mustMove(t, p, coordinator, activeOnly.ID, "in-progress")

	opsNeeds := mustCreateType(t, p, "ops: needs", "chore")
	mustMove(t, p, coordinator, opsNeeds.ID, "in-progress")
	mustMove(t, p, developer, opsNeeds.ID, "review")

	// The project-scope, watching coordinator has no wait armed: an
	// Unwatched entry, project-wide, that must not be counted into either
	// workflow.
	if err := p.RecordUnwatched(coordinator); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := p.NeedsYouView(s)
	if len(v.Unwatched) != 1 {
		t.Fatalf("Unwatched = %+v, want one entry for coordinator", v.Unwatched)
	}

	counts := unwrap(p.WorkflowCounts(s))
	if len(counts) != 2 {
		t.Fatalf("WorkflowCounts = %+v, want exactly delivery and ops", counts)
	}
	if got, want := counts["delivery"], (WorkflowCounts{Active: 3, NeedsYou: 5}); got != want {
		t.Errorf("counts[delivery] = %+v, want %+v", got, want)
	}
	if got, want := counts["ops"], (WorkflowCounts{Active: 2, NeedsYou: 1}); got != want {
		t.Errorf("counts[ops] = %+v, want %+v", got, want)
	}
}
