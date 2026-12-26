package profile

import (
	"errors"
	"strings"
	"testing"
)

func TestItemLinesHoldsWhatARoleMayDo(t *testing.T) {
	t.Parallel()
	p := &Profile{
		Agents: map[string]Agent{"developer": {}, "tester": {}, "architect": {Scope: ScopeProject}},
		Workflows: map[string]*Workflow{"w": {Statuses: map[string]Status{
			"doing": {Owner: "developer"},
		}}},
	}
	typ := func(open Actors) *ItemType {
		return &ItemType{
			Args: map[string]ItemArg{"text": {Required: true, Help: "What."}, "at": {Help: "When."}},
			Open: ItemOpen{
				Restrict: open, When: "Open it.", Roles: map[string]string{"developer": "Say why."},
			},
			Outcomes: map[string]ItemOutcome{
				"drop": {Restrict: Actors{ActorOpener}, Note: ItemNoteRequired, When: "It is wrong."},
				"seen": {Restrict: Actors{ActorHuman}},
				"sort": {Restrict: Actors{"tester"}, Command: "sort"},
			},
		}
	}
	opened := []string{
		"acs item open ID remark [--arg at=VALUE] TEXT",
		"  at: When.",
		"  TEXT: What.",
		"  Open it.",
	}
	dropped := []string{"  Close: acs item close ID SEQ drop NOTE", "    It is wrong."}
	sorted := []string{"  Close: acs sort ID [SEQ...]"}
	join := func(parts ...[]string) string {
		var lines []string
		for _, part := range parts {
			lines = append(lines, part...)
		}
		return strings.Join(lines, "\n")
	}
	developer := join(opened, []string{"  Say why."}, dropped)
	for _, tc := range []struct {
		open       Actors
		role, want string
	}{
		{Actors{ActorAny}, "developer", developer},
		{Actors{ActorOwner}, "developer", developer},
		{Actors{ActorOwner}, "tester", join(sorted)},
		{Actors{ActorProject}, "architect", join(opened, dropped)},
		{Actors{ActorProject}, "developer", ""},
		{Actors{"developer"}, "tester", join(sorted)},
		{Actors{ActorHuman}, "developer", ""},
	} {
		p.Items = map[string]*ItemType{"remark": typ(tc.open)}
		if got := strings.Join(p.ItemLines("remark", tc.role), "\n"); got != tc.want {
			t.Errorf("open %v, role %s:\n%s\nwant:\n%s", tc.open, tc.role, got, tc.want)
		}
	}
}

func TestValidateItemsLimitsTheWordsOfTheProse(t *testing.T) {
	t.Parallel()
	words := func(n int) string { return strings.Repeat("word ", n) }
	validate := func(n int) error {
		p := &Profile{Agents: map[string]Agent{"developer": {}}, Items: map[string]*ItemType{"remark": {
			Open: ItemOpen{Restrict: Actors{ActorAny}, When: words(n), Roles: map[string]string{"developer": words(n)}},
			Outcomes: map[string]ItemOutcome{
				"seen": {Restrict: Actors{ActorHuman}, When: words(n), Roles: map[string]string{"developer": words(n)}},
			},
		}}}
		return errors.Join(p.validateItems()...)
	}
	if err := validate(ItemProseWordLimit); err != nil {
		t.Errorf("%d words: %v, want none", ItemProseWordLimit, err)
	}
	err := validate(ItemProseWordLimit + 1)
	if err == nil {
		t.Fatal("41 words pass")
	}
	for _, at := range []string{"open.when", "open.roles.developer", "outcomes.seen.when", "outcomes.seen.roles.developer"} {
		if want := "items.remark." + at + ": 41 words, the limit is 40 words"; !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}
