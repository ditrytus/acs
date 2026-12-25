package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// withTerminal makes isTerminalFunc report on as long as the test runs,
// simulating a human's terminal without a real tty: the test harness
// captures stdout through [os.Pipe], which is never a terminal.
func withTerminal(t *testing.T, on bool) {
	t.Helper()
	orig := isTerminalFunc
	isTerminalFunc = func(*os.File) bool { return on }
	t.Cleanup(func() { isTerminalFunc = orig })
}

// withUserConfig points $HOME at a fresh directory with the given user
// config file content at .config/acs/config.yaml, so [loadUserConfig]
// reads it without touching the real machine's own file.
func withUserConfig(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "acs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
}

// TestRunShowSessionAndBlockedByKeepLegacyOrder locks in that a session
// line and a blocked-by line print in the order the text format always
// printed them: the session line, then blocked by, with no blank line
// between them. ACS-42 split that block into a "sessions" section; this
// is the one existing combination that a different section boundary could
// have reordered.
func TestRunShowSessionAndBlockedByKeepLegacyOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(outputProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "test2", Prefix: "S", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	human := board.Actor{Name: "human"}
	blocker, err := p.CreateTask(human, board.NewTask{Title: "blocker", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	main, err := p.CreateTask(human, board.NewTask{Title: "main task", Type: "feature", BlockedBy: []string{blocker.ID}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeSessionSpawned, main.ID, board.SessionSpawned{
			Agent: "developer", Name: "acs-s-2-developer", Backend: "cmux", Ref: "workspace:1",
		})
		if err != nil {
			return nil, err
		}
		e.Actor = "coordinator"
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "developer")
	out, err := captureStdout(t, func() error { return runShow(root, []string{main.ID}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}

	sessionLine := "session developer: cmux workspace:1 (acs-s-2-developer, open)\n  background: not known"
	blockedLine := "blocked by " + blocker.ID
	si := strings.Index(out, sessionLine)
	bi := strings.Index(out, blockedLine)
	if si < 0 || bi < 0 {
		t.Fatalf("expected both %q and %q in output:\n%s", sessionLine, blockedLine, out)
	}
	if bi != si+len(sessionLine)+1 {
		t.Errorf("blocked by must follow the session line directly, with no blank line in between:\n%s", out)
	}
}

// TestRunShowHeaderPrintsTheResolvedRepo checks that `acs show`'s header
// names a task's own resolved repository (ACS-103) once acs.yaml declares
// repos:: the entry a "repo" label names, or "(default)" for a task with
// no such label. A project with no repos: at all keeps printing no repo
// line, the same header it always printed.
func TestRunShowHeaderPrintsTheResolvedRepo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(outputProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	otherWorkdir := t.TempDir()
	cfg := board.Config{
		Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true,
		Repos: map[string]board.RepoConfig{"other": {Workdir: otherWorkdir}},
	}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	human := board.Actor{Name: "human"}
	labeled, err := p.CreateTask(human, board.NewTask{Title: "work", Type: "feature", Labels: map[string]string{"repo": "other"}})
	if err != nil {
		t.Fatal(err)
	}
	unlabeled, err := p.CreateTask(human, board.NewTask{Title: "other work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error { return runShow(root, []string{labeled.ID}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if want := "repo other (workdir " + otherWorkdir + ")"; !strings.Contains(out, want) {
		t.Errorf("expected %q in output:\n%s", want, out)
	}

	out, err = captureStdout(t, func() error { return runShow(root, []string{unlabeled.ID}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(out, "repo (default) (workdir "+root+")") {
		t.Errorf("expected a default repo line naming the project root in output:\n%s", out)
	}
}

// TestRunShowHeaderHasNoRepoLineWithNoReposSection checks that a project
// with no repos: in acs.yaml prints no repo line at all: today's header,
// byte for byte, for every project this field does not touch (ACS-103).
func TestRunShowHeaderHasNoRepoLineWithNoReposSection(t *testing.T) {
	_, root, id := outputFixture(t)
	out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if strings.Contains(out, "\nrepo ") {
		t.Errorf("a project with no repos: must print no repo line:\n%s", out)
	}
}

// TestRunShowLinksSection checks that a task's real links print in text,
// right after its blocked-by line with no blank line, and that --sections
// links keeps only the links field in -o json.
func TestRunShowLinksSection(t *testing.T) {
	p, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := p.LinkTask(board.Actor{Name: "developer"}, id, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	blockedLine := "blocked by T-1, T-2"
	linksLine := "links pr https://example.com/pr/1"
	bi := strings.Index(out, blockedLine)
	li := strings.Index(out, linksLine)
	if bi < 0 || li < 0 {
		t.Fatalf("expected both %q and %q in output:\n%s", blockedLine, linksLine, out)
	}
	if li != bi+len(blockedLine)+1 {
		t.Errorf("links must follow blocked-by directly, with no blank line in between:\n%s", out)
	}

	jsonOut, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "-o", "json", "--sections", "links"})
	})
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &m); err != nil {
		t.Fatalf("output did not parse as json: %v\n%s", err, jsonOut)
	}
	links, ok := m["links"].(map[string]any)
	if !ok || links["pr"] != "https://example.com/pr/1" {
		t.Errorf("links filtered json = %v, want the pr link", m)
	}
	if _, ok := m["id"]; ok {
		t.Errorf("id must not be in a json view filtered to links: %s", jsonOut)
	}
}

// TestRunShowLabelsSection proves that `acs show` carries a task's labels,
// in its text section and its structured output.
func TestRunShowLabelsSection(t *testing.T) {
	p, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	if _, err := p.EditTask(board.Actor{Name: "developer"}, board.Edit{ID: id, Label: map[string]string{"initiative": "acs-96"}}); err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(out, "labels initiative=acs-96") {
		t.Errorf("expected a labels line in output:\n%s", out)
	}

	jsonOut, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "-o", "json", "--sections", "labels"})
	})
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &m); err != nil {
		t.Fatalf("output did not parse as json: %v\n%s", err, jsonOut)
	}
	labels, ok := m["labels"].(map[string]any)
	if !ok || labels["initiative"] != "acs-96" {
		t.Errorf("labels filtered json = %v, want the initiative label", m)
	}
	if _, ok := m["id"]; ok {
		t.Errorf("id must not be in a json view filtered to labels: %s", jsonOut)
	}
}

// TestRunShowTransitionsSectionMarksATriggeredOneByTriggerNotByMove is
// ACS-71's acceptance criterion 3: a triggered transition (review -> done
// in the shipped example profile, on: pr-merged) prints as "by trigger
// pr-merged", with a "not now" reason, never as a plain "->" move a human
// could type.
func TestRunShowTransitionsSectionMarksATriggeredOneByTriggerNotByMove(t *testing.T) {
	t.Setenv("ACS_AGENT", "developer")

	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	human := board.Actor{Name: "human"}
	task, err := p.CreateTask(human, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "coordinator"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "developer"}, board.Move{ID: task.ID, To: "review"}); err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error { return runShow(root, []string{task.ID}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(out, "accept-on-merge: by trigger pr-merged -> done") {
		t.Errorf("output has no by-trigger label for accept-on-merge:\n%s", out)
	}
	if !strings.Contains(out, "not now:") || !strings.Contains(out, "fires by trigger pr-merged") {
		t.Errorf("output has no refusal reason naming the trigger:\n%s", out)
	}
	if strings.Contains(out, "accept-on-merge: -> done") {
		t.Errorf("a triggered transition must not print as a plain move:\n%s", out)
	}
}

// TestRunShowSectionsGoldenFiles checks each named section choice: the
// literal example from the task's own spec, a removal from the default,
// and one section alone.
func TestRunShowSectionsGoldenFiles(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	cases := map[string]string{
		"chosen-order":     "header,transitions,body",
		"remove-history":   "-history",
		"transitions-only": "transitions",
		"history-only":     "history",
	}
	for name, sections := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := captureStdout(t, func() error {
				return runShow(root, []string{id, "--sections", sections})
			})
			if err != nil {
				t.Fatalf("runShow err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "show.sections."+name+".golden"), out)
		})
	}
}

// TestRunShowSectionsUnknownNameIsAnError checks that an unrecognized
// --sections name is refused, naming the known sections.
func TestRunShowSectionsUnknownNameIsAnError(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	_, err := captureStdout(t, func() error { return runShow(root, []string{id, "--sections", "nope"}) })
	if err == nil || !strings.Contains(err.Error(), "unknown section") {
		t.Fatalf("runShow err = %v, want an unknown section error", err)
	}
}

// TestRunShowSectionsMixedStyleIsAnError checks that mixing a plain name
// with a "-name" removal in one --sections value is refused.
func TestRunShowSectionsMixedStyleIsAnError(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	_, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "--sections", "header,-history"})
	})
	if err == nil || !strings.Contains(err.Error(), "mixes") {
		t.Fatalf("runShow err = %v, want a mixed-style error", err)
	}
}

// TestRunShowSectionsFilterJSON checks that --sections keeps only the
// fields of the chosen sections in -o json, and that json without
// --sections is the unfiltered, unchanged view.
func TestRunShowSectionsFilterJSON(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	out, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "-o", "json", "--sections", "body,history"})
	})
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("output did not parse as json: %v\n%s", err, out)
	}
	if _, ok := m["body"]; !ok {
		t.Errorf("body missing from filtered json: %s", out)
	}
	if _, ok := m["history"]; !ok {
		t.Errorf("history missing from filtered json: %s", out)
	}
	for _, key := range []string{"id", "title", "status", "transitions", "sessions", "last_note"} {
		if _, ok := m[key]; ok {
			t.Errorf("%s must not be in a json view filtered to body,history: %s", key, out)
		}
	}
}

// TestRunShowSectionsHeaderIncludesPriority checks that the header section's
// json fields carry a task's priority.
func TestRunShowSectionsHeaderIncludesPriority(t *testing.T) {
	p, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	n := 3
	if _, err := p.EditTask(board.Actor{Name: "developer"}, board.Edit{ID: id, Priority: &n, SetPriority: true}); err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "-o", "json", "--sections", "header"})
	})
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("output did not parse as json: %v\n%s", err, out)
	}
	if got, ok := m["priority"]; !ok || got != float64(3) {
		t.Errorf("priority = %v, ok = %v, want 3: %s", got, ok, out)
	}
}

// TestRunShowColorGoldenFile checks --color always's ANSI output against a
// golden file.
func TestRunShowColorGoldenFile(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	out, err := captureStdout(t, func() error { return runShow(root, []string{id, "--color", "always"}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Fatalf("--color always must emit ANSI codes:\n%s", out)
	}
	goldenCompare(t, filepath.Join("testdata", "show.color-always.golden"), out)
}

// TestRunShowColorAutoIsOffWithoutATerminal checks that, with no --color
// flag and no terminal (the test harness's pipe), the text output carries
// no ANSI codes: the no-terminal default is unchanged from before ACS-42.
func TestRunShowColorAutoIsOffWithoutATerminal(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("no --color flag and no terminal must not emit ANSI codes:\n%s", out)
	}
	goldenCompare(t, filepath.Join("testdata", "show.text.golden"), out)
}

// TestRunShowNoColorEnvTurnsColorOffOnATerminal checks that NO_COLOR (see
// https://no-color.org) turns color off even when the output is a
// terminal.
func TestRunShowNoColorEnvTurnsColorOffOnATerminal(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	withTerminal(t, true)
	t.Setenv("NO_COLOR", "1")

	out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("NO_COLOR must turn color off on a terminal:\n%s", out)
	}
}

// TestRunShowColorFlagWinsOverNoColorEnv checks that an explicit --color
// flag overrides NO_COLOR.
func TestRunShowColorFlagWinsOverNoColorEnv(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	t.Setenv("NO_COLOR", "1")

	out, err := captureStdout(t, func() error { return runShow(root, []string{id, "--color", "always"}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(out, "\x1b[") {
		t.Errorf("--color always must win over NO_COLOR:\n%s", out)
	}
}

// TestRunShowUserConfigAppliesOnlyOnATerminal checks that the user config
// file's show.sections and show.color apply on a terminal, and are
// ignored without one, even though the file exists: an agent's output
// never depends on a human's personal config.
func TestRunShowUserConfigAppliesOnlyOnATerminal(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	withUserConfig(t, "show:\n  sections: [header, transitions]\n  color: always\n")

	withoutTerminal, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if strings.Contains(withoutTerminal, "\x1b[") {
		t.Errorf("the config file must be ignored without a terminal:\n%s", withoutTerminal)
	}
	if strings.Contains(withoutTerminal, "\nhistory:\n") == false {
		t.Errorf("without a terminal, the config file's sections must not apply either; history is missing:\n%s", withoutTerminal)
	}

	withTerminal(t, true)
	onTerminal, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if !strings.Contains(onTerminal, "\x1b[") {
		t.Errorf("the config file's color must apply on a terminal:\n%s", onTerminal)
	}
	if strings.Contains(onTerminal, "\nhistory:") {
		t.Errorf("the config file's sections must apply on a terminal; history must not print:\n%s", onTerminal)
	}
}

// TestRunShowFlagWinsOverUserConfig checks that a --sections or --color
// flag overrides the user config file's default, on a terminal.
func TestRunShowFlagWinsOverUserConfig(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	withUserConfig(t, "show:\n  sections: [header]\n  color: always\n")
	withTerminal(t, true)

	out, err := captureStdout(t, func() error {
		return runShow(root, []string{id, "--sections", "header,history", "--color", "never"})
	})
	if err != nil {
		t.Fatalf("runShow err = %v", err)
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("--color never must win over the config file's color: always:\n%s", out)
	}
	if !strings.Contains(out, "\nhistory:\n") {
		t.Errorf("--sections header,history must win over the config file's sections: [header]:\n%s", out)
	}
}

// TestRunShowUserConfigUnknownSectionIsAnError checks that a bad section
// name in the user config file is refused, on a terminal.
func TestRunShowUserConfigUnknownSectionIsAnError(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	withUserConfig(t, "show:\n  sections: [nope]\n")
	withTerminal(t, true)

	_, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err == nil || !strings.Contains(err.Error(), "unknown section") {
		t.Fatalf("runShow err = %v, want an unknown section error", err)
	}
}

func TestRunRejectClosesAnAssumptionAndShowPrintsIt(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if err := assumeTask(p, board.Actor{Name: "developer"}, "", task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	seq := s.Tasks[task.ID].OpenItems()[0].Seq

	if err := runShort("reject")(root, []string{task.ID, strconv.Itoa(seq)}); err == nil {
		t.Error("a missing note must be an error")
	}
	out, err := captureStdout(t, func() error {
		return runShort("reject")(root, []string{task.ID, strconv.Itoa(seq), "use", "B"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, fmt.Sprintf("%s: assumption #%d rejected by", task.ID, seq)) {
		t.Errorf("output = %q", out)
	}
	shown, err := captureStdout(t, func() error { return runShow(root, []string{task.ID}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shown, "rejected by human: use B") || !strings.Contains(shown, "(rejected)") {
		t.Errorf("show = %q, want the rejection under the assumption", shown)
	}
}

// TestStackedOnShowsBothWaysAndUnstackClearsIt checks `acs create
// --stacked-on`, `acs show` on both ends of a stack, and `acs edit
// --unstack`.
func TestStackedOnShowsBothWaysAndUnstackClearsIt(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("CLAUDECODE", "")
	if err := runCreate(root, []string{"--title", "base", "--type", "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := runCreate(root, []string{"--title", "top", "--type", "feature", "--stacked-on", "T-5"}); err != nil {
		t.Fatal(err)
	}
	top, base := "T-6", "T-5"
	out, err := captureStdout(t, func() error { return runShow(root, []string{top}) })
	if err != nil {
		t.Fatal(err)
	}
	if want := "stacked on " + base + " (branch none yet, "; !strings.Contains(out, want) {
		t.Errorf("show of the stacked task lacks %q:\n%s", want, out)
	}
	out, err = captureStdout(t, func() error { return runShow(root, []string{base}) })
	if err != nil {
		t.Fatal(err)
	}
	if want := "stacked by: " + top; !strings.Contains(out, want) {
		t.Errorf("show of the base lacks %q:\n%s", want, out)
	}
	if err := runEdit(root, []string{top, "--unstack"}); err != nil {
		t.Fatal(err)
	}
	out, err = captureStdout(t, func() error { return runShow(root, []string{top}) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "stacked on "+base) {
		t.Errorf("show after --unstack still prints the base:\n%s", out)
	}
	if err := runEdit(root, []string{top, "--stacked-on", base, "--unstack"}); err == nil {
		t.Error("--stacked-on with --unstack must be refused")
	}
}

// TestAfterShowsBothWaysAndRemoveAfterClearsIt checks `acs create --after`,
// `acs show` on both ends of an after relation, and `acs edit
// --remove-after`.
func TestAfterShowsBothWaysAndRemoveAfterClearsIt(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("CLAUDECODE", "")
	if err := runCreate(root, []string{"--title", "first", "--type", "feature"}); err != nil {
		t.Fatal(err)
	}
	if err := runCreate(root, []string{"--title", "second", "--type", "feature", "--after", "T-5"}); err != nil {
		t.Fatal(err)
	}
	show := func(id string) string {
		out, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := show("T-6"); !strings.Contains(out, "after: T-5 (") {
		t.Errorf("show of the waiting task lacks the after line:\n%s", out)
	}
	if out := show("T-5"); !strings.Contains(out, "awaited by: T-6") {
		t.Errorf("show of the awaited task lacks the awaited by line:\n%s", out)
	}
	if err := runEdit(root, []string{"T-6", "--remove-after", "T-5"}); err != nil {
		t.Fatal(err)
	}
	if out := show("T-6"); strings.Contains(out, "after:") {
		t.Errorf("show after --remove-after still prints the list:\n%s", out)
	}
}
