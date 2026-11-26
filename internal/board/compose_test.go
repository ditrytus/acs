package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// composeFixture loads testdata/compose/child/profile.yaml: a two-level
// chain (parent, child) over the embedded root, with a coordinator note
// the child overrides and a developer note it inherits from the parent.
func composeFixture(t *testing.T) *Project {
	t.Helper()
	return newProject(t, "testdata/compose/child/profile.yaml")
}

// checkGolden compares got with testdata/compose/name.golden.
// Set ACS_UPDATE_GOLDEN=1 to write got as the new golden content instead of
// comparing, when the fixture or the generator changes on purpose.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "compose", name+".golden")
	if os.Getenv("ACS_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s: composed prompt does not match the golden file (rerun with ACS_UPDATE_GOLDEN=1 if the change is intended)\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

// TestComposePromptCoordinatorGolden proves the composed prompt of the
// coordinator, over the fixture's two-level chain: the root's own
// coordinator base, appended to the parent's own coordinator prose (an
// agent type the root already declares, so this is the append case, not
// prompt_mode: replace), the harness section, the three ownership rules,
// then one entry per status of the fixture's one workflow — the coordinator
// covers all of them — with the (in-progress, coordinator) note the child
// overrides.
func TestComposePromptCoordinatorGolden(t *testing.T) {
	p := composeFixture(t)
	c, err := p.ComposePrompt("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "coordinator", c.Text)
}

// TestComposePromptDeveloperGolden proves the composed prompt of the
// developer: the root's generic task-agent base, the parent's own
// developer prose, the harness section (no ownership rules: only the
// coordinator carries those), and one entry per status the developer's
// type owns plus the workflow's interrupts — here just in-progress, since
// the fixture has none — with the (in-progress, developer) note the child
// inherits from the parent, untouched.
func TestComposePromptDeveloperGolden(t *testing.T) {
	p := composeFixture(t)
	c, err := p.ComposePrompt("developer", "")
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "developer", c.Text)
}

// TestComposePromptCoversEveryTransitionAndStatus proves acceptance
// criterion 3: every transition name and status of the merged fixture
// profile shows up somewhere in the coordinator's own generated entries,
// because the coordinator's prompt covers every status of every workflow.
func TestComposePromptCoversEveryTransitionAndStatus(t *testing.T) {
	p := composeFixture(t)
	c, err := p.ComposePrompt("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}
	for wname, w := range p.Profile.Workflows {
		for sname := range w.Statuses {
			if !strings.Contains(c.Text, sname) {
				t.Errorf("status %s (workflow %s) does not appear in the coordinator's composed prompt", sname, wname)
			}
		}
		for _, tr := range w.AllTransitions() {
			if !strings.Contains(c.Text, tr.Name) {
				t.Errorf("transition %s (workflow %s) does not appear in the coordinator's composed prompt", tr.Name, wname)
			}
		}
	}
}

// TestComposePromptSharedNotePrintedOnce proves that a note two workflows
// share by status name — testdata/compose/shared-note declares "blocked" in
// both its workflows a and b, both owned by human, so both resolve the same
// notes/blocked/coordinator.md — appears once in the coordinator's own
// composed prompt, not once per workflow: the second entry points at the
// first instead of repeating it.
func TestComposePromptSharedNotePrintedOnce(t *testing.T) {
	p := newProject(t, "testdata/compose/shared-note/profile.yaml")
	c, err := p.ComposePrompt("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}

	const note = "the one note for blocked, shared by workflow a and workflow b"
	if n := strings.Count(c.Text, note); n != 1 {
		t.Errorf("the shared note appears %d times in the composed prompt, want 1:\n%s", n, c.Text)
	}
	if !strings.Contains(c.Text, "Note: as for blocked (a) above.") {
		t.Errorf("the second entry must point at the first instead of repeating the note:\n%s", c.Text)
	}
}

// TestComposePromptQuestionsWindowGivesTheWindowVariant (ACS-95) proves
// acceptance criterion 2: a composed prompt's own harness section is the
// window variant for an agent type that sets questions: window, and the
// ordinary variant for one that does not — testdata/spawn/profile.yaml's
// tester and developer, the same fixture
// [TestSpawnLauncherScriptKeepsTheInWindowQuestionToolForQuestionsWindow]
// exercises end to end through the launcher script.
func TestComposePromptQuestionsWindowGivesTheWindowVariant(t *testing.T) {
	p := newProject(t, "testdata/spawn/profile.yaml")

	tester, err := p.ComposePrompt("tester", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tester.Text, "keeps its in-window question tool") {
		t.Errorf("tester's composed prompt = %q, want the window variant of the harness section", tester.Text)
	}
	if strings.Contains(tester.Text, "no in-window question tool") {
		t.Errorf("tester's composed prompt = %q, want no trace of the board variant", tester.Text)
	}

	developer, err := p.ComposePrompt("developer", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(developer.Text, "no in-window question tool") {
		t.Errorf("developer's composed prompt = %q, want the board variant of the harness section: developer sets no questions: field", developer.Text)
	}
	if strings.Contains(developer.Text, "keeps its in-window question tool") {
		t.Errorf("developer's composed prompt = %q, want no trace of the window variant", developer.Text)
	}
}

// TestComposePromptUnknownPlaceholder proves that a placeholder the
// generator does not know is an error naming it, not a token left in the
// text a session would see.
func TestComposePromptUnknownPlaceholder(t *testing.T) {
	if _, err := fillPlaceholders("before {{no.such.fact}} after", map[string]string{"project.name": "x"}); err == nil {
		t.Error("an unknown placeholder must be an error")
	} else if !strings.Contains(err.Error(), "no.such.fact") {
		t.Errorf("error = %q, want it to name the unknown placeholder", err)
	}

	got, err := fillPlaceholders("project {{project.name}}", map[string]string{"project.name": "acs"})
	if err != nil || got != "project acs" {
		t.Errorf("a known placeholder must be filled in: got = %q, err = %v", got, err)
	}
}

// TestComposePromptMergesIdenticalInterruptEntries proves that two
// workflows that generate the same entry for a status share one block under
// a heading that names both, and that no status heading appears twice.
func TestComposePromptMergesIdenticalInterruptEntries(t *testing.T) {
	p := newProject(t, "testdata/compose/merge-entries/profile.yaml")
	c, err := p.ComposePrompt("developer", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"### awaiting-decision (delivery, operations)", "### awaiting-task (delivery, operations)"} {
		if n := strings.Count(c.Text, h); n != 1 {
			t.Errorf("heading %q appears %d times, want 1:\n%s", h, n, c.Text)
		}
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(c.Text, "\n") {
		if !strings.HasPrefix(line, "### ") {
			continue
		}
		if seen[line] {
			t.Errorf("heading %q appears twice", line)
		}
		seen[line] = true
	}
	parts, err := p.ComposePromptParts("developer", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range parts {
		if strings.HasPrefix(pt.Name, "awaiting-") && !strings.HasSuffix(pt.Name, "(delivery, operations)") {
			t.Errorf("part name %q does not name both workflows", pt.Name)
		}
	}
}

// TestComposePromptKeepsDifferingEntriesApart proves that two workflows
// whose entries for one status differ keep two blocks.
func TestComposePromptKeepsDifferingEntriesApart(t *testing.T) {
	p := newProject(t, "testdata/compose/merge-entries/profile.yaml")
	c, err := p.ComposePrompt("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"### new (delivery)", "### new (operations)"} {
		if n := strings.Count(c.Text, h); n != 1 {
			t.Errorf("heading %q appears %d times, want 1:\n%s", h, n, c.Text)
		}
	}
}

// TestComposePromptSaysAnswerFirstOnce proves that the decision interrupt's
// text says that the human answers first and then moves the task, once in
// the whole prompt.
func TestComposePromptSaysAnswerFirstOnce(t *testing.T) {
	p := newProject(t, "testdata/compose/merge-entries/profile.yaml")
	c, err := p.ComposePrompt("developer", "")
	if err != nil {
		t.Fatal(err)
	}
	const sentence = "When your question asks the human to move the task, say that they answer first, which returns the task, and then move it."
	if n := strings.Count(c.Text, sentence); n != 1 {
		t.Errorf("the answer-first sentence appears %d times, want 1:\n%s", n, c.Text)
	}
}

// TestComposePromptStatusPreviewHasOneOrder proves that a preview of one
// status that several workflows share is one text on every run, with the
// workflows in the order of their names.
func TestComposePromptStatusPreviewHasOneOrder(t *testing.T) {
	p := newProject(t, "testdata/compose/status-order/profile.yaml")
	const heading = "### awaiting-decision (delivery, operations, sessions)\n"
	var first string
	for run := range 20 {
		c, err := p.ComposePrompt("developer", "awaiting-decision")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(c.Text, heading) {
			t.Fatalf("run %d: no heading %q:\n%s", run, heading, c.Text)
		}
		if run == 0 {
			first = c.Text
		}
		if c.Text != first {
			t.Fatalf("run %d differs from the first run:\n%s\n--- first ---\n%s", run, c.Text, first)
		}
	}
}
