package profile

import (
	"path/filepath"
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

func TestCheckProseMovesRefusesUnreachableStatus(t *testing.T) {
	p := moveCheckDir(t, map[string]string{
		"notes/dev/developer.md":    "text\n```\nacs move $ACS_TASK done\n```\n",
		"agents/developer.md":       "Run `acs move \"$ACS_TASK\" review` when done.\nThen acs move ACS-12 draft.\n",
		"notes/review/human.md":     "acs move ID done\n",
		"notes/review/developer.md": "acs move <task> <status>\nacs move $ACS_TASK review\n",
	})
	errs, err := p.CheckProseMoves()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range errs {
		got = append(got, filepath.Base(e.Path)+"|"+e.Role+"|"+e.Status+"|"+e.From+"|"+strings.Join(e.Reachable, ","))
	}
	want := map[string]bool{
		"developer.md|developer|done|dev|review": true,
		"developer.md|developer|draft||review":   true,
		"developer.md|developer|review|review|":  true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d errors %q, want %d", len(got), got, len(want))
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("unexpected error %q", g)
		}
	}
	msg := errs[0].Error()
	for _, part := range []string{":2: ", "the developer has no transition to done", "from dev it may move to review"} {
		found := false
		for _, e := range errs {
			if strings.Contains(e.Error(), part) {
				found = true
			}
		}
		if !found && !strings.Contains(msg, part) {
			t.Errorf("no error contains %q", part)
		}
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
