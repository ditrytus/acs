package dashboard

import (
	"encoding/json"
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
	for status, want := range map[string]string{
		"new":    `{"start":1,"empty":2,"third":0}`,
		"listed": `{"a":0,"b":2,"c":1}`,
		"empty":  `{"leave":0}`,
	} {
		places := map[string]int{}
		data, err := json.Marshal(humanMoves(p.Workflows["delivery"], status))
		if err != nil {
			t.Fatal(err)
		}
		var moves []struct {
			Name     string `json:"name"`
			Shortcut int    `json:"shortcut"`
		}
		if err := json.Unmarshal(data, &moves); err != nil {
			t.Fatal(err)
		}
		for _, m := range moves {
			places[m.Name] = m.Shortcut
		}
		var wanted map[string]int
		if err := json.Unmarshal([]byte(want), &wanted); err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(places)
		expected, _ := json.Marshal(wanted)
		if string(got) != string(expected) {
			t.Errorf("%s: shortcuts = %s, want %s", status, got, expected)
		}
	}
}
