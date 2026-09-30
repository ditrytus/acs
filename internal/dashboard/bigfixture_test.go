package dashboard

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
)

// bigFixtureProfileYAML is a two-workflow profile — "delivery", the main
// path, and "operations", a second and smaller one — with everything the
// picture must draw at least once: a shelf status, both interrupt kinds, a
// send-back (a back edge), a triggered transition, and a work-in-progress
// limit. It mirrors the shape of ACS's own project profile, generically.
// "abandon" carries a check validator that always fails, with multi-line
// output: it is the one live way to click a button in the dev server and
// see the engine's own refusal in place (ACS-74's acceptance criterion 1),
// since every other move this fixture leaves open for a human to click
// passes. [bigFixture] itself also attempts it once, on [richTitle], so the
// event panel (ACS-75's acceptance criterion 1) has a real check.ran event
// with an output tail to expand, with no click needed for a screenshot.
const bigFixtureProfileYAML = `
profile: bigfixture
agents:
  coordinator: {scope: project, watch: true}
  developer:   {limit: 20}
  reviewer:    {scope: project}
task_types: {feature: delivery, bug: delivery, chore: delivery, ops: operations}
triggers:
  pr-merged: {probe: pr-merged.sh}
workflows:
  delivery:
    initial: draft
    statuses:
      draft:             {category: todo,   owner: coordinator}
      parked:            {category: frozen, owner: coordinator}
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer, instance: reuse}
      review:            {category: active, owner: human}
      blocked:           {category: frozen, owner: human}
      awaiting-decision: {category: frozen, interrupt: decision}
      awaiting-task:     {category: frozen, interrupt: task}
      done:              {category: done,   final: true}
      dropped:           {category: done,   final: true}
    transitions:
      draft-to-new: {from: draft, to: new, restrict: [coordinator, human]}
      park:         {from: draft, to: parked, restrict: [coordinator, human]}
      unpark:       {from: parked, to: draft, restrict: [coordinator, human]}
      drop-draft:   {from: draft, to: dropped, restrict: human}
      start:        {from: new, to: in-progress, restrict: [coordinator, human]}
      drop-new:     {from: new, to: dropped, restrict: human}
      hand-over:    {from: in-progress, to: review, restrict: developer}
      block:        {from: in-progress, to: blocked, restrict: [developer, coordinator]}
      unblock:      {from: blocked, to: in-progress, restrict: [coordinator, human]}
      abandon:      {from: in-progress, to: dropped, restrict: human, validate: [check: "echo 'go build ./...'; echo 'cmd/dashboard/main.go:42: undefined: renderPanel'; exit 1"]}
      accept:            {from: review, to: done, restrict: human}
      accept-on-merge:   {from: review, to: done, on: pr-merged, order: 1}
      send-back:         {from: review, to: in-progress, restrict: human}
  operations:
    initial: new
    statuses:
      new:               {category: todo,   owner: coordinator}
      rollout:           {category: active, owner: developer, instance: new}
      blocked:           {category: frozen, owner: human}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
      dropped:           {category: done,   final: true}
    transitions:
      start:   {from: new, to: rollout, restrict: [coordinator, human]}
      drop:    {from: new, to: dropped, restrict: human}
      finish:  {from: rollout, to: done, restrict: human}
      block:   {from: rollout, to: blocked, restrict: coordinator}
      unblock: {from: blocked, to: rollout, restrict: [coordinator, human]}
`

// bigFixture builds a board with at least 40 tasks, at least 12 of them
// open (not done or dropped), spread across both workflows: enough to
// check, by eye, that no chip overlaps another and no title is cut without
// an ellipsis (working rule of ACS-73). The project itself carries an
// emoji, and richTitle its own "emoji" label, so a look at the picture
// also covers both of a task's own emoji sources and the project's own
// (ACS-126). It is used by TestDevServer, which only runs when asked; see
// that test for how to open it in a browser.
func bigFixture(t *testing.T) (*board.Project, string) {
	t.Helper()
	dir := t.TempDir()
	profilePath := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(profilePath, []byte(bigFixtureProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pr-merged.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "bigboard", Prefix: "B", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true, Emoji: "🦊"}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	clock := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return clock }
	tick := func() { clock = clock.Add(4 * time.Minute) }

	human := board.Actor{Name: "human"}
	coordinator := board.Actor{Name: "coordinator"}
	developer1 := board.Actor{Name: "developer", Session: "sess-1"}
	developer2 := board.Actor{Name: "developer", Session: "sess-2"}
	reviewer1 := board.Actor{Name: "reviewer", Session: "sess-3"}

	create := func(actor board.Actor, nt board.NewTask) *board.Task {
		t.Helper()
		tick()
		task, err := p.CreateTask(actor, nt)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	move := func(actor board.Actor, id, to string) {
		t.Helper()
		tick()
		if _, err := p.MoveTask(actor, board.Move{ID: id, To: to}); err != nil {
			t.Fatalf("move %s to %s: %v", id, to, err)
		}
	}
	ask := func(actor board.Actor, id, text string) {
		t.Helper()
		tick()
		if _, err := p.AskTask(actor, board.Ask{ID: id, Text: text}); err != nil {
			t.Fatalf("ask %s: %v", id, err)
		}
	}
	askBlocked := func(actor board.Actor, id, blockedBy string) {
		t.Helper()
		tick()
		if _, err := p.AskTask(actor, board.Ask{ID: id, BlockedBy: blockedBy}); err != nil {
			t.Fatalf("ask --blocked-by %s: %v", id, err)
		}
	}
	note := func(actor board.Actor, id, text string) {
		t.Helper()
		tick()
		if err := p.NoteTask(actor, id, text); err != nil {
			t.Fatal(err)
		}
	}
	assume := func(actor board.Actor, id, text string) {
		t.Helper()
		tick()
		if err := p.AssumeTask(actor, id, text); err != nil {
			t.Fatal(err)
		}
	}
	hook := func(actor board.Actor, id string, kind harness.HookKind, d harness.HookData) {
		t.Helper()
		tick()
		if err := p.RecordHook(actor, id, kind, d); err != nil {
			t.Fatal(err)
		}
	}

	// Bulk filler: plain tasks in every todo/active/frozen status, and a
	// generous pile of done and dropped ones, so the collapsed counts are
	// worth looking at.
	fillerTitles := []string{
		"tidy up the error messages", "add a retry to the probe runner",
		"rename the wip limit field", "cut the flaky sleep from the poll test",
		"document the exit codes", "split the render package",
		"cache the profile chain", "fix the off-by-one in the layer count",
		"add a --dry-run to move", "unify the two JSON encoders",
		"prune the old checkpoint format", "speed up the fold on a cold cache",
	}
	statusPaths := [][]string{
		{"draft", "new"}, {"draft", "new"}, {"draft", "new"},
		{"draft", "new", "in-progress"}, {"draft", "new", "in-progress"}, {"draft", "new", "in-progress"},
		{"draft", "new", "in-progress", "review"}, {"draft", "new", "in-progress", "review"},
		{"draft", "new", "in-progress", "blocked"},
		{"draft"}, {"draft"}, {"draft", "parked"},
	}
	for i, path := range statusPaths {
		task := create(coordinator, board.NewTask{Title: fillerTitles[i%len(fillerTitles)], Type: "feature"})
		for _, to := range path[1:] {
			actor := coordinator
			switch to {
			case "review", "blocked":
				actor = developer1
			}
			move(actor, task.ID, to)
		}
	}

	doneTitles := []string{
		"ship the first cut of the picture", "wire the event stream to the badge",
		"land the golden files for /api/workflows", "cut the release notes",
		"fix the flaky guard test", "add the port hash test",
		"write the getting-started walkthrough", "add acs wait --full",
		"land the profile inheritance chain", "clean up the harness detection",
	}
	for i, title := range doneTitles {
		task := create(human, board.NewTask{Title: title, Type: "feature"})
		move(coordinator, task.ID, "new")
		move(coordinator, task.ID, "in-progress")
		move(developer1, task.ID, "review")
		move(human, task.ID, "done")
		_ = i
	}
	droppedTitles := []string{
		"try a terminal UI for the board", "a second log format",
		"a plugin system for validators", "a REST client generator",
		"move state into sqlite",
	}
	for _, title := range droppedTitles {
		task := create(human, board.NewTask{Title: title, Type: "feature"})
		move(coordinator, task.ID, "new")
		move(human, task.ID, "dropped")
	}

	// Rich tasks: everything a chip's own badges can show.
	blocker := create(human, board.NewTask{Title: "extract the layout algorithm", Type: "feature"})
	move(coordinator, blocker.ID, "new")
	move(coordinator, blocker.ID, "in-progress")

	priority := 1
	richTitle := create(human, board.NewTask{
		Title: `Draw the picture: layered graph, tinted status boxes, chips with every badge, and the "quote" in a title to prove escaping`,
		Type:  "feature",
		Body: "The long title above must end in an ellipsis, not a hard cut. See the design " +
			"notes at https://example.com/acs-73-design-notes, and " + blocker.ID + " for the layout algorithm it blocks on.",
		BlockedBy: []string{blocker.ID},
		Priority:  &priority,
		Labels:    map[string]string{"emoji": "🚀"},
	})
	move(coordinator, richTitle.ID, "new")
	move(coordinator, richTitle.ID, "in-progress")
	hook(developer1, richTitle.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-1", Cwd: root})
	note(developer1, richTitle.ID, "wiring the SVG overlay")
	// A URL here also renders as a link in the event panel's own
	// task.assumed summary, not only in the task tab's own assumption row.
	assume(developer1, richTitle.ID, "assuming the profile never nests a workflow inside another, per https://example.com/acs-profile-schema")

	// A cmux-backed session, so richTitle's own chip and task tab show the
	// "jump to a window" button (D23, ACS-75): this pairs, by agent and
	// position, with the hook session started above.
	tick()
	appendRawEvent(t, p, board.TypeSessionSpawned, richTitle.ID, "developer", board.SessionSpawned{
		Agent: "developer", Name: "acs-bigboard-" + richTitle.ID + "-developer", Backend: "cmux", Ref: "workspace:12",
	})

	// A second, plain-terminal session of a different agent, with no
	// recorded backend: richTitle's own chip and task tab show two session
	// lines (ACS-125), only the first with a "jump to a window" button.
	hook(reviewer1, richTitle.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-3", Cwd: root})

	waiting := create(human, board.NewTask{Title: "pick the layering algorithm: Sugiyama or longest-path", Type: "feature"})
	move(coordinator, waiting.ID, "new")
	move(coordinator, waiting.ID, "in-progress")
	hook(developer2, waiting.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-2", Cwd: root})
	hook(developer2, waiting.ID, harness.HookWaiting, harness.HookData{SessionID: "sess-2", WaitMessage: "Claude needs your permission"})
	ask(developer2, waiting.ID, "Longest-path is simpler and stable; Sugiyama minimizes crossings. Which one?")

	blockedByTask := create(human, board.NewTask{Title: "finish the vendored layout library review", Type: "chore"})
	move(coordinator, blockedByTask.ID, "new")

	waitsOnTask := create(human, board.NewTask{Title: "wire the FLIP animation for a moved chip", Type: "feature"})
	move(coordinator, waitsOnTask.ID, "new")
	move(coordinator, waitsOnTask.ID, "in-progress")
	askBlocked(developer1, waitsOnTask.ID, blockedByTask.ID)

	stopped := create(human, board.NewTask{Title: "add the dark-mode screenshot to the PR", Type: "feature"})
	move(coordinator, stopped.ID, "new")
	move(coordinator, stopped.ID, "in-progress")
	hook(developer1, stopped.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-3", Cwd: root})
	hook(developer1, stopped.ID, harness.HookStop, harness.HookData{SessionID: "sess-3", MessageTail: "took the 1600x1000 screenshot"})

	stuckOnPermission := create(human, board.NewTask{Title: "add the force confirmation to the task tab", Type: "feature"})
	move(coordinator, stuckOnPermission.ID, "new")
	move(coordinator, stuckOnPermission.ID, "in-progress")
	hook(developer1, stuckOnPermission.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-4", Cwd: root})
	hook(developer1, stuckOnPermission.ID, harness.HookWaiting, harness.HookData{SessionID: "sess-4", WaitMessage: "Claude needs your permission to run a shell command"})

	sentBack := create(human, board.NewTask{Title: "reduce the shelf connector's curve", Type: "bug"})
	move(coordinator, sentBack.ID, "new")
	move(coordinator, sentBack.ID, "in-progress")
	move(developer1, sentBack.ID, "review")
	note(human, sentBack.ID, "the curve overlaps the box below it; try a shorter control point")
	move(human, sentBack.ID, "in-progress") // send-back: a back edge, must not decide layers

	blockedNow := create(human, board.NewTask{Title: "pin the vendored SVG marker ids", Type: "chore"})
	move(coordinator, blockedNow.ID, "new")
	move(coordinator, blockedNow.ID, "in-progress")
	move(developer1, blockedNow.ID, "blocked")
	note(developer1, blockedNow.ID, "waiting on a clean machine to test Safari's marker scoping")

	parkedOne := create(coordinator, board.NewTask{Title: "a WebGL renderer for very large boards", Type: "feature"})
	move(coordinator, parkedOne.ID, "parked")

	// A handful more open todo/active tasks so the counts read naturally.
	for i := range 3 {
		task := create(coordinator, board.NewTask{Title: fmt.Sprintf("small cleanup #%d", i+1), Type: "chore"})
		move(coordinator, task.ID, "new")
		if i == 1 {
			move(coordinator, task.ID, "in-progress")
		}
	}

	// operations: a second, smaller workflow underneath.
	opsNew := create(coordinator, board.NewTask{Title: "adopt the new dashboard binary", Type: "ops"})
	opsRollout := create(coordinator, board.NewTask{Title: "roll the profile change out to the live board", Type: "ops"})
	move(coordinator, opsRollout.ID, "rollout")
	// blockedByTask (delivery) blocks opsBlocked (operations): a
	// cross-workflow dependency, so the overlay's own lines-across-workflows
	// case (ACS-122) has a real pair to draw, not only same-workflow ones.
	opsBlocked := create(coordinator, board.NewTask{
		Title:     "roll out the vendored layout library",
		Type:      "ops",
		BlockedBy: []string{blockedByTask.ID},
	})
	move(coordinator, opsBlocked.ID, "rollout")
	move(coordinator, opsBlocked.ID, "blocked")
	opsAsk := create(coordinator, board.NewTask{Title: "roll out the new default port range", Type: "ops"})
	move(coordinator, opsAsk.ID, "rollout")
	ask(developer1, opsAsk.ID, "Keep 7300-7999, or widen it now that more projects share one machine?")
	for i := range 3 {
		task := create(coordinator, board.NewTask{Title: fmt.Sprintf("finished rollout #%d", i+1), Type: "ops"})
		move(coordinator, task.ID, "rollout")
		move(human, task.ID, "done")
	}
	opsDropped := create(coordinator, board.NewTask{Title: "roll out a config format that never shipped", Type: "ops"})
	move(human, opsDropped.ID, "dropped")
	_ = opsNew

	// The coordinator watches (bigFixtureProfileYAML sets watch: true) but
	// has no wait armed: the one way "Needs you" shows an Unwatched entry.
	tick()
	if err := p.RecordUnwatched(coordinator); err != nil {
		t.Fatal(err)
	}

	// abandon always fails its own check, with multi-line output: attempting
	// it here, last, on a task that stays in-progress either way, gives the
	// event panel's own default (most recent) page a real check.ran event
	// to expand, with no click needed for a screenshot.
	tick()
	if _, err := p.MoveTask(human, board.Move{ID: richTitle.ID, To: "dropped"}); err == nil {
		t.Fatal("abandon must fail its own check")
	}

	return p, root
}
