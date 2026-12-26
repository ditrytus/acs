package profile

import (
	"errors"
	"slices"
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
				"sort": {Restrict: Actors{"tester"}, Command: "sort", Roles: map[string]string{"tester": "Sort it last.", "developer": "Never."}},
			},
		}
	}
	opened := []string{
		"acs item open ID remark [--arg at=VALUE] TEXT",
		"  at: When.",
		"  TEXT: What.",
		"  Open it.",
	}
	dropped := []string{"  Close: acs item close ID ITEM drop NOTE", "    It is wrong."}
	sorted := []string{"  Close: acs sort ID [SEQ...] | ID SEQ NOTE", "    Sort it last."}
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
		{Actors{ActorHuman}, "", join(opened, []string{"  For developer: Say why."}, dropped,
			[]string{"  Close: acs item close ID ITEM seen [NOTE]", "  Close: acs sort ID [SEQ...] | ID SEQ NOTE", "    For developer: Never.", "    For tester: Sort it last."})},
	} {
		p.Items = map[string]*ItemType{"remark": typ(tc.open)}
		if got := strings.Join(p.ItemLines("remark", tc.role), "\n"); got != tc.want {
			t.Errorf("open %v, role %s:\n%s\nwant:\n%s", tc.open, tc.role, got, tc.want)
		}
	}
}

func TestLongItemProseLimitsTheWords(t *testing.T) {
	t.Parallel()
	words := func(n int) string { return strings.Repeat("word ", n) }
	typed := func(n int) *Profile {
		return &Profile{Agents: map[string]Agent{"developer": {}}, Items: map[string]*ItemType{"remark": {
			Open: ItemOpen{Restrict: Actors{ActorAny}, When: words(n), Roles: map[string]string{"developer": words(n)}},
			Outcomes: map[string]ItemOutcome{
				"seen": {Restrict: Actors{ActorHuman}, When: words(n), Roles: map[string]string{"developer": words(n)}},
			},
		}}}
	}
	if err := typed(ItemProseWordLimit).LongItemProse(); err != nil {
		t.Errorf("%d words: %v, want none", ItemProseWordLimit, err)
	}
	long := typed(ItemProseWordLimit + 1)
	if err := errors.Join(long.validateItems()...); err != nil {
		t.Errorf("validateItems = %v: a long sentence must not stop the load of a profile", err)
	}
	err := long.LongItemProse()
	if err == nil {
		t.Fatal("41 words pass")
	}
	for _, at := range []string{"open.when", "open.roles.developer", "outcomes.seen.when", "outcomes.seen.roles.developer"} {
		if want := "items.remark." + at + ": 41 words, the limit is 40 words"; !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestTheLineOfAnswerIsTheSyntaxOfTheEngine(t *testing.T) {
	question := &ItemType{
		Open:     ItemOpen{Restrict: Actors{ActorAny}, Command: CommandAsk},
		Outcomes: map[string]ItemOutcome{"answer": {Restrict: Actors{ActorAny}, Command: CommandAnswer, Note: ItemNoteRequired}},
	}
	lines := (&Profile{Items: map[string]*ItemType{"question": question}}).ItemLines("question", "")
	if want := "  Close: acs answer ID [--question N] TEXT"; !slices.Contains(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
}
