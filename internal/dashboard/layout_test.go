package dashboard

import (
	"reflect"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

// layoutFixture parses one workflow named "work" from a minimal profile
// document, for a test that only cares about [layoutWorkflow]'s own rules.
func layoutFixture(t *testing.T, yamlBody string) *profile.Workflow {
	t.Helper()
	p, err := profile.Parse([]byte(`
profile: layout-test
agents: {coordinator: {scope: project}}
task_types: {feature: work}
workflows:
  work:
` + yamlBody))
	if err != nil {
		t.Fatal(err)
	}
	return p.Workflows["work"]
}

// TestLayoutWorkflowLayersThePath checks the four rules by category: todo
// and active statuses lay out left to right by the longest chain of forward
// transitions from the initial status; a frozen, non-interrupt status goes
// to the shelf instead of a layer; an interrupt status is neither; a done
// status still gets its own layer, at the end of its own chain — dropped
// reaches layer 2 straight from in-progress (abandon), the same layer as
// review, one short of done's own layer 3 through review (accept).
func TestLayoutWorkflowLayersThePath(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      new:               {category: todo, owner: coordinator}
      in-progress:       {category: active, owner: coordinator}
      review:            {category: active, owner: coordinator}
      blocked:           {category: frozen, owner: coordinator}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done, final: true}
      dropped:           {category: done, final: true}
    transitions:
      start:      {from: new, to: in-progress, restrict: human}
      hand-over:  {from: in-progress, to: review, restrict: human}
      send-back:  {from: review, to: in-progress, restrict: human}
      block:      {from: in-progress, to: blocked, restrict: human}
      unblock:    {from: blocked, to: in-progress, restrict: human}
      accept:     {from: review, to: done, restrict: human}
      abandon:    {from: in-progress, to: dropped, restrict: human}
`)
	layers, shelf := layoutWorkflow(w)

	want := [][]string{{"new"}, {"in-progress"}, {"review", "dropped"}, {"done"}}
	if !reflect.DeepEqual(layers, want) {
		t.Errorf("layers = %v, want %v", layers, want)
	}
	if wantShelf := []string{"blocked"}; !reflect.DeepEqual(shelf, wantShelf) {
		t.Errorf("shelf = %v, want %v", shelf, wantShelf)
	}
	for _, layer := range layers {
		for _, name := range layer {
			if name == "awaiting-decision" {
				t.Error("an interrupt status must not get a layer")
			}
		}
	}
}

// TestLayoutWorkflowSendBackIsNotForward checks that a transition back to an
// earlier status (review -> in-progress) does not pull in-progress into a
// later layer than the one its own forward chain from new gives it: the
// longest-path rule takes the forward edge (new -> in-progress), not the
// backward one, for in-progress's own layer.
func TestLayoutWorkflowSendBackIsNotForward(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      new:         {category: todo, owner: coordinator}
      in-progress: {category: active, owner: coordinator}
      review:      {category: active, owner: coordinator}
      done:        {category: done, final: true}
    transitions:
      start:      {from: new, to: in-progress, restrict: human}
      hand-over:  {from: in-progress, to: review, restrict: human}
      send-back:  {from: review, to: in-progress, restrict: human}
      accept:     {from: review, to: done, restrict: human}
`)
	layers, _ := layoutWorkflow(w)
	want := [][]string{{"new"}, {"in-progress"}, {"review"}, {"done"}}
	if !reflect.DeepEqual(layers, want) {
		t.Errorf("layers = %v, want %v", layers, want)
	}
}

// TestLayoutWorkflowLongestChainWins checks that a status two chains reach,
// one direct and one through an extra status, lands one layer past the
// longer of the two — the rule a naive "first chain wins" BFS would get
// wrong.
func TestLayoutWorkflowLongestChainWins(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      new:      {category: todo, owner: coordinator}
      detour:   {category: active, owner: coordinator}
      target:   {category: active, owner: coordinator}
    transitions:
      direct: {from: new, to: target, restrict: human}
      first:  {from: new, to: detour, restrict: human}
      second: {from: detour, to: target, restrict: human}
`)
	layers, _ := layoutWorkflow(w)
	want := [][]string{{"new"}, {"detour"}, {"target"}}
	if !reflect.DeepEqual(layers, want) {
		t.Errorf("layers = %v, want %v", layers, want)
	}
}

// TestLayoutWorkflowShelfKeepsProfileOrder checks that shelf lists every
// frozen, non-interrupt status in the order the profile declares them, not
// sorted, and never a status that is on the path or an interrupt.
func TestLayoutWorkflowShelfKeepsProfileOrder(t *testing.T) {
	w := layoutFixture(t, `
    statuses:
      new:               {category: todo, owner: coordinator}
      parked:            {category: frozen, owner: coordinator}
      in-progress:       {category: active, owner: coordinator}
      blocked:           {category: frozen, owner: coordinator}
      awaiting-task:     {category: frozen, interrupt: task}
    transitions:
      start:   {from: new, to: in-progress, restrict: human}
      park:    {from: new, to: parked, restrict: human}
      unpark:  {from: parked, to: new, restrict: human}
      block:   {from: in-progress, to: blocked, restrict: human}
      unblock: {from: blocked, to: in-progress, restrict: human}
`)
	_, shelf := layoutWorkflow(w)
	want := []string{"parked", "blocked"}
	if !reflect.DeepEqual(shelf, want) {
		t.Errorf("shelf = %v, want %v", shelf, want)
	}
}
