package dashboard

import "testing"

// TestNoteMandatoryTransitions checks the three kinds of move the page
// requires a note for, and that an ordinary forward move, a resume out of a
// freeze, and the one dedicated way to finish do not require one.
func TestNoteMandatoryTransitions(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      draft:       {category: todo,   owner: coordinator}
      parked:      {category: frozen, owner: coordinator}
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: coordinator}
      review:      {category: active, owner: coordinator}
      blocked:     {category: frozen, owner: coordinator}
      done:        {category: done,   final: true}
      dropped:     {category: done,   final: true}
    transitions:
      park:        {from: draft, to: parked, restrict: human}
      unpark:      {from: parked, to: draft, restrict: human}
      draft-to-new: {from: draft, to: new, restrict: human}
      drop-draft:  {from: draft, to: dropped, restrict: human}
      start:       {from: new, to: in-progress, restrict: human}
      drop-new:    {from: new, to: dropped, restrict: human}
      hand-over:   {from: in-progress, to: review, restrict: human}
      block:       {from: in-progress, to: blocked, restrict: human}
      unblock:     {from: blocked, to: in-progress, restrict: human}
      send-back:   {from: review, to: in-progress, restrict: human}
      accept:      {from: review, to: done, restrict: human}
`)
	got := noteMandatoryTransitions(w)

	want := map[string]bool{
		"park":       true, // freezes the task
		"drop-draft": true, // a shared sink: also reachable from new
		"drop-new":   true, // same shared sink
		"block":      true, // freezes the task
		"send-back":  true, // backward: review comes after in-progress
	}
	for name := range want {
		if !got[name] {
			t.Errorf("%s: note_mandatory = false, want true", name)
		}
	}

	notWant := []string{"unpark", "draft-to-new", "start", "hand-over", "unblock", "accept"}
	for _, name := range notWant {
		if got[name] {
			t.Errorf("%s: note_mandatory = true, want false", name)
		}
	}
}

// TestNoteMandatoryTransitionsSingleSourceDoneIsNotADrop checks that a
// done-category status reached by only one transition — the workflow's own
// dedicated way to finish — never requires a note, even though it shares
// its category with a true drop bucket elsewhere in the same workflow.
func TestNoteMandatoryTransitionsSingleSourceDoneIsNotADrop(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: coordinator}
      done:    {category: done,   final: true}
      dropped: {category: done,   final: true}
    transitions:
      start:  {from: new, to: rollout, restrict: human}
      finish: {from: rollout, to: done, restrict: human}
      drop:   {from: new, to: dropped, restrict: human}
`)
	got := noteMandatoryTransitions(w)
	if got["finish"] {
		t.Error(`"finish" is the only way into "done"; it must not require a note`)
	}
	if got["drop"] {
		t.Error(`"drop" is also the only way into "dropped" here; it must not require a note`)
	}
}
