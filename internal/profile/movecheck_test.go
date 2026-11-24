package profile

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const moveCheckProfile = `profile: mc
agents:
  coordinator: {model: opus}
  developer: {model: sonnet, limit: 1}
task_types: {feature: delivery}
triggers:
  merged: {probe: probe.sh}
workflows:
  delivery:
    initial: draft
    statuses:
      draft: {category: todo, owner: human}
      dev: {category: active, owner: developer}
      review: {category: active, owner: human}
      done: {category: done, final: true}
    transitions:
      release: {from: draft, to: dev, restrict: human}
      hand-over: {from: dev, to: review, restrict: [developer, human]}
      accept-on-merge: {from: review, to: done, on: merged}
`

func moveCheckDir(t *testing.T, files map[string]string) *Profile {
	t.Helper()
	dir := t.TempDir()
	writeProbe(t, filepath.Join(dir, "probe.sh"))
	writeProfile(t, filepath.Join(dir, "profile.yaml"), moveCheckProfile)
	for name, text := range files {
		writeProfile(t, filepath.Join(dir, name), text)
	}
	p, err := Load(filepath.Join(dir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func moveLines(t *testing.T, p *Profile, root string) []string {
	t.Helper()
	errs, err := p.CheckProseMoves()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range errs {
		got = append(got, strings.TrimPrefix(e.Error(), root+string(filepath.Separator)))
	}
	return got
}

func TestCheckProseMovesRefusesUnreachableStatus(t *testing.T) {
	p := moveCheckDir(t, map[string]string{
		"notes/dev/developer.md":    "text\n```\nacs move $ACS_TASK done\n```\n",
		"agents/developer.md":       "Run `acs move \"$ACS_TASK\" review` when done.\nThen acs move ACS-12 draft.\n",
		"notes/review/human.md":     "acs move ID done\n",
		"notes/review/developer.md": "acs move <task> <status>\nacs move $ACS_TASK review\n",
	})
	want := []string{
		"agents/developer.md:2: acs move … draft: the developer has no transition to draft; it may move to review",
		"notes/dev/developer.md:3: acs move … done: the developer has no transition to done; from dev it may move to review",
		"notes/review/developer.md:2: acs move … review: the developer has no transition to review; from review it may move to nothing",
	}
	got := moveLines(t, p, filepath.Dir(p.Path))
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCheckProseMovesReadsTheNearestNoteOnly(t *testing.T) {
	root := t.TempDir()
	writeProbe(t, filepath.Join(root, "lib", "probe.sh"))
	writeProfile(t, filepath.Join(root, "lib", "profile.yaml"), moveCheckProfile)
	writeProfile(t, filepath.Join(root, "lib", "notes", "dev", "developer.md"), "acs move $ACS_TASK done\n")
	writeProfile(t, filepath.Join(root, "profile.yaml"), "profile: child\nextends: lib/profile.yaml\n")
	writeProfile(t, filepath.Join(root, "notes", "dev", "developer.md"), "acs move $ACS_TASK review\n")
	p, err := Load(filepath.Join(root, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := moveLines(t, p, root); len(got) != 0 {
		t.Fatalf("got %q, want none", got)
	}
}

func TestCheckProseMovesStartsAtTheLastReplace(t *testing.T) {
	root := t.TempDir()
	writeProbe(t, filepath.Join(root, "lib", "probe.sh"))
	writeProfile(t, filepath.Join(root, "lib", "profile.yaml"), moveCheckProfile)
	writeProfile(t, filepath.Join(root, "lib", "agents", "developer.md"), "acs move $ACS_TASK done\n")
	writeProfile(t, filepath.Join(root, "profile.yaml"), "profile: child\nextends: lib/profile.yaml\nagents:\n  developer: {prompt_mode: replace}\n")
	writeProfile(t, filepath.Join(root, "agents", "developer.md"), "acs move $ACS_TASK review\n")
	p, err := Load(filepath.Join(root, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := moveLines(t, p, root); len(got) != 0 {
		t.Fatalf("got %q, want none", got)
	}
}

func TestCheckProseMovesReadsTheOwnersActivityFile(t *testing.T) {
	p := moveCheckDir(t, map[string]string{"activities/dev/SKILL.md": "acs move $ACS_TASK done\n"})
	want := []string{"activities/dev/SKILL.md:1: acs move … done: the developer has no transition to done; from dev it may move to review"}
	if got := moveLines(t, p, filepath.Dir(p.Path)); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCheckProseMovesHumanMayNameAnyDeclaredStatus(t *testing.T) {
	p := moveCheckDir(t, map[string]string{"notes/review/human.md": "acs move $ACS_TASK done\n"})
	errs, err := p.CheckProseMoves()
	if err != nil || len(errs) != 0 {
		t.Fatalf("errs = %v, err = %v; want none", errs, err)
	}
}

func TestCheckProseMovesTriggeredTransitionCountsForNoRole(t *testing.T) {
	p := moveCheckDir(t, map[string]string{"agents/developer.md": "acs move $ACS_TASK done\n"})
	errs, err := p.CheckProseMoves()
	if err != nil || len(errs) != 1 {
		t.Fatalf("errs = %v, err = %v; want one", errs, err)
	}
}
