package profile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// migrateFixture copies testdata/legacy-personal (a snapshot of the old,
// deprecated list-form personal profile, with its trigger probes) into a
// temporary directory, so a test can migrate it without touching the
// checked-in file.
func migrateFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile("testdata/legacy-personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "triggers"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"github-pr-merged.sh", "github-review-submitted.sh"} {
		data, err := os.ReadFile(filepath.Join("testdata/legacy-personal/triggers", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "triggers", name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestMigrateProducesAValidMapFormProfile(t *testing.T) {
	path := migrateFixture(t)
	before, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !before.Workflows["delivery"].Transitions.Legacy {
		t.Fatal("the fixture must still be the deprecated list form before migrating")
	}
	wantEdges := before.Workflows["delivery"].Mermaid()
	wantEdges = stripEdgeLabels(wantEdges)

	res, err := Migrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Workflows != 1 {
		t.Errorf("Workflows = %d, want 1", res.Workflows)
	}
	if res.Transitions != len(before.Workflows["delivery"].AllTransitions()) {
		t.Errorf("Transitions = %d, want %d", res.Transitions, len(before.Workflows["delivery"].AllTransitions()))
	}
	if len(res.LostComments) != 0 {
		t.Errorf("LostComments = %v, want none: the fixture has no per-item comments", res.LostComments)
	}
	if err := os.WriteFile(path, res.Data, 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := Load(path)
	if err != nil {
		t.Fatalf("the migrated profile does not validate: %v\n%s", err, res.Data)
	}
	if after.Workflows["delivery"].Transitions.Legacy {
		t.Error("the migrated profile must no longer be the deprecated list form")
	}
	if got := stripEdgeLabels(after.Workflows["delivery"].Mermaid()); got != wantEdges {
		t.Errorf("the workflow diagram changed apart from the labels:\nbefore:\n%s\nafter:\n%s", wantEdges, got)
	}

	// A profile that is already the map form has nothing to migrate.
	res2, err := Migrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Workflows != 0 {
		t.Errorf("a second migrate must find nothing left to do, got Workflows = %d", res2.Workflows)
	}
}

// stripEdgeLabels drops everything after the " : " on each Mermaid edge
// line, so two diagrams can be compared by their nodes and edges alone,
// ignoring the transition names and other labels beside them.
func stripEdgeLabels(diagram string) string {
	var out []string
	for line := range strings.Lines(diagram) {
		if before, _, found := strings.Cut(line, " : "); found {
			line = before + "\n"
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

func TestMigrateKeepsOrderForTriggeredTransitions(t *testing.T) {
	path := migrateFixture(t)
	res, err := Migrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, res.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["delivery"]
	got := w.TriggeredFrom("review")
	if len(got) != 2 {
		t.Fatalf("TriggeredFrom(review) = %v, want 2 transitions", got)
	}
	// The fixture lists review -> in-progress (on: review-submitted)
	// before review -> done (on: pr-merged): today's "first one listed
	// wins" must survive the migration as review-submitted's lower order.
	if got[0].To != "in-progress" || got[1].To != "done" {
		t.Errorf("TriggeredFrom(review) = %v, want review-submitted (to in-progress) before pr-merged (to done)", got)
	}
}

func TestMigrateOnAProfileWithNoLegacyWorkflowChangesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	data, err := os.ReadFile("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "triggers"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"changes-requested.sh", "approved.sh"} {
		data, err := os.ReadFile(filepath.Join("testdata/triggers", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "triggers", name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "actions"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join("testdata/actions", "notify-tracker.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "actions", "notify-tracker.sh"), data, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Migrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Workflows != 0 || res.Data != nil {
		t.Errorf("res = %+v, want an untouched result", res)
	}
}

func TestMigrateRefusesAProfileThatDoesNotValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte("profile: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(path); err == nil {
		t.Error("Migrate must refuse a profile that does not validate")
	}
}

// migrateCommentedFixture is [migrateFixture]'s profile with a comment
// above the transitions: line (kept) and one above a transition inside the
// list (lost).
func migrateCommentedFixture(t *testing.T) string {
	t.Helper()
	path := migrateFixture(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	src = strings.Replace(src, "    transitions:\n",
		"    # kept: above the transitions: line\n    transitions:\n", 1)
	src = strings.Replace(src,
		"      - {from: new, to: in-progress, restrict: [coordinator, human], validate: [blockers: done]}\n",
		"      # lost: above one transition of the list\n"+
			"      - {from: new, to: in-progress, restrict: [coordinator, human], validate: [blockers: done]}\n", 1)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateKeepsACommentAboveTheListAndWarnsAboutOneInside(t *testing.T) {
	path := migrateCommentedFixture(t)
	res, err := Migrate(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.LostComments, "delivery") {
		t.Errorf("LostComments = %v, want it to name \"delivery\"", res.LostComments)
	}
	if !strings.Contains(string(res.Data), "kept: above the transitions: line") {
		t.Errorf("the comment above transitions: was not kept:\n%s", res.Data)
	}
	if strings.Contains(string(res.Data), "lost: above one transition of the list") {
		t.Errorf("the comment inside the list was kept; want it dropped:\n%s", res.Data)
	}
	if err := os.WriteFile(path, res.Data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("the migrated profile does not load: %v\n%s", err, res.Data)
	}
}
