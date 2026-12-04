package dashboard

import (
	"maps"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

// TestHumanMovesNumbersTheShortcuts checks which moves a row offers, and in
// which order, for each form of a status's shortcuts.
func TestHumanMovesNumbersTheShortcuts(t *testing.T) {
	t.Parallel()
	const src = `
profile: p
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:     {category: todo, owner: human}
      listed:  {category: todo, owner: human, shortcuts: [c, theirs, b]}
      empty:   {category: todo, owner: human, shortcuts: []}
      done:    {category: done, final: true}
    transitions:
      start:   {from: new, to: listed, restrict: human}
      empty:   {from: new, to: empty, restrict: human}
      third:   {from: new, to: done, restrict: human}
      a:       {from: listed, to: done, restrict: human}
      b:       {from: listed, to: new, restrict: human}
      c:       {from: listed, to: empty, restrict: human}
      theirs:  {from: listed, to: listed, restrict: coordinator}
      leave:   {from: empty, to: done, restrict: human}
`
	p, err := profile.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for status, want := range map[string]map[string]int{
		"new":    {"start": 1, "empty": 2, "third": 0},
		"listed": {"a": 0, "b": 2, "c": 1},
		"empty":  {"leave": 0},
	} {
		got := map[string]int{}
		for _, m := range humanMoves(p.Workflows["delivery"], status) {
			got[m.Name] = m.Shortcut
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: shortcuts = %v, want %v", status, got, want)
		}
	}
}
