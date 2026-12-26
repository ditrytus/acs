package profile

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestValidateItems(t *testing.T) {
	t.Parallel()
	outcome := map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}}}
	remark := func(change func(*ItemType)) *ItemType {
		it := &ItemType{Open: ItemOpen{Restrict: Actors{ActorAny}}, Outcomes: outcome}
		change(it)
		return it
	}
	rootEntry := ItemRoute{To: ActorOpener, Else: "architect", Say: "read"}
	route := func(entries ...ItemRoute) func(*ItemType) {
		return func(t *ItemType) {
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Route: entries}}
		}
	}
	rootItems := map[string]*ItemType{"remark": remark(route(rootEntry))}
	options := func(outcomes ...string) func(*ItemType) {
		return func(t *ItemType) {
			t.Response = ItemResponseChoice
			t.Args = map[string]ItemArg{"colors": {Kind: ItemArgOptions, Required: true}}
			t.Outcomes = map[string]ItemOutcome{}
			for _, name := range outcomes {
				t.Outcomes[name] = ItemOutcome{Restrict: Actors{ActorHuman}}
			}
		}
	}
	for _, tc := range []struct {
		name, typ string
		change    func(*ItemType)
		legacy    map[string]string
		want      string
	}{
		{"a good type", "remark", func(*ItemType) {}, nil, ""},
		{"a name of the page", "question", func(*ItemType) {}, nil, "kind of its own"},
		{"a bad name", "Remark", func(*ItemType) {}, nil, "must match"},
		{"opener may open", "remark", func(t *ItemType) { t.Open.Restrict = Actors{ActorOpener} }, nil, "names nobody"},
		{"an unknown actor", "remark", func(t *ItemType) { t.Open.Restrict = Actors{"nobody"} }, nil, "not an agent type"},
		{"no outcome", "remark", func(t *ItemType) { t.Outcomes = nil }, nil, "no outcome"},
		{"a kind of argument", "remark", func(t *ItemType) { t.Args = map[string]ItemArg{"at": {Kind: "time"}} }, nil, "not implemented"},
		{"a response", "remark", func(t *ItemType) { t.Response = "choices" }, nil, "not implemented"},
		{"a choice of outcomes", "remark", func(t *ItemType) { t.Response = "choice" }, nil, ""},
		{"options of the opener", "remark", options("seen"), nil, ""},
		{"options without a choice", "remark", func(t *ItemType) {
			options("seen")(t)
			t.Response = ""
		}, nil, "needs response: choice"},
		{"options that are not required", "remark", func(t *ItemType) {
			options("seen")(t)
			t.Args = map[string]ItemArg{"colors": {Kind: ItemArgOptions}}
		}, nil, "is required"},
		{"options for two outcomes of the human", "remark", options("seen", "other"), nil, "exactly one outcome"},
		{"a command for the outcome of an option", "remark", func(t *ItemType) {
			options("seen")(t)
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Command: "saw"}}
		}, nil, "not implemented"},
		{"a hold of the current status", "remark", func(t *ItemType) { t.Holds = []Hold{{Leave: &StatusSet{Current: true}}} }, nil, ""},
		{"a hold with no key", "remark", func(t *ItemType) { t.Holds = []Hold{{}} }, nil, "one of leave and enter"},
		{"a hold of an unknown status", "remark", func(t *ItemType) { t.Holds = []Hold{{Enter: &StatusSet{Statuses: []string{"gone"}}}} }, nil, "no workflow has the status"},
		{"a hold of an unknown category", "remark", func(t *ItemType) { t.Holds = []Hold{{Enter: &StatusSet{Category: "busy"}}} }, nil, "is not known"},
		{"a hold of no status", "remark", func(t *ItemType) { t.Holds = []Hold{{Leave: &StatusSet{}}} }, nil, "is empty"},
		{"a choice of the hold without holds", "remark", func(t *ItemType) { t.Open.Hold = ItemHoldOpener }, nil, "holds nothing"},
		{"another choice of the hold", "remark", func(t *ItemType) { t.Open.Hold = "human" }, nil, "not implemented"},
		{"a kind of legacy", "remark", func(*ItemType) {}, map[string]string{"question": "remark"}, "not implemented"},
		{"legacy names no type", "remark", func(*ItemType) {}, map[string]string{LegacyAssumption: "gone"}, "not a type"},
		{"a route with no to", "remark", route(ItemRoute{}), nil, "has no to"},
		{"a route to twice", "remark", route(ItemRoute{To: ActorOwner}, ItemRoute{To: ActorOwner}), nil, "there twice"},
		{"a route with an unknown else", "remark", route(ItemRoute{To: ActorOpener, Else: "nobody"}), nil, `else "nobody"`},
		{"a say of two lines", "remark", route(ItemRoute{To: ActorOwner, Say: "one\ntwo"}), nil, "must be one line"},
		{"a say with the characters of an Enter", "remark", route(ItemRoute{To: ActorOwner, Say: `one\ntwo`}), nil, "must be one line"},
		{"a say with a tab", "remark", route(ItemRoute{To: ActorOwner, Say: "one\ttwo"}), nil, "must be one line"},
		{"a say of a block with one line", "remark", route(ItemRoute{To: ActorOwner, Say: "one\n"}), nil, ""},
		{"a done word of two lines", "remark", func(t *ItemType) {
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Done: "one\ntwo"}}
		}, nil, "must be one line"},
		{"the root's own entry", "remark", route(rootEntry), nil, ""},
		{"legacy names a type with other outcomes", "remark", func(*ItemType) {}, map[string]string{LegacyAssumption: "remark"}, `no outcome "acknowledge"`},
		{"a command", "remark", func(t *ItemType) { t.Open.Command = "remark" }, nil, ""},
		{"a command of the engine", "remark", func(t *ItemType) { t.Open.Command = "move" }, nil, `items.remark.open.command: "move" is a command of the engine`},
		{"a command with a space", "remark", func(t *ItemType) { t.Open.Command = "say so" }, nil, "must match"},
		{"a command named twice", "remark", func(t *ItemType) {
			t.Open.Command = "seen"
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Command: "seen"}}
		}, nil, `the command "seen" is named twice`},
		{"a command that one type names twice", "remark", func(t *ItemType) {
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Command: "saw"}, "gone": {Restrict: Actors{ActorHuman}, Command: "saw"}}
		}, nil, `the command "saw" is named twice by the type "remark"`},
		{"a flag of the engine", "remark", func(t *ItemType) { t.Open.Flag = "blocked-by" }, nil, `"blocked-by" is a flag of the engine`},
		{"a flag of an outcome", "remark", func(t *ItemType) {
			t.Outcomes = map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Flag: "saw"}}
		}, nil, "not implemented"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &Profile{Items: map[string]*ItemType{tc.typ: remark(tc.change)}, Legacy: tc.legacy, rootItems: rootItems}
			err := errors.Join(p.validateItems()...)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("validateItems = %v, want none", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("validateItems = %v, want %q", err, tc.want)
			case tc.want == "not implemented" && !errors.Is(err, ErrNotImplemented):
				t.Errorf("validateItems = %v, want ErrNotImplemented", err)
			}
		})
	}
}

func TestAStatusSetInYAML(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"current":            "current",
		"[new, review]":      "new, review",
		"{category: active}": "category active",
		"now":                "",
		"{categroy: active}": "",
	} {
		var s StatusSet
		err := yaml.Unmarshal([]byte(text), &s)
		switch {
		case want == "" && err == nil:
			t.Errorf("%s: no error", text)
		case want != "" && (err != nil || s.String() != want):
			t.Errorf("%s = %q, %v, want %q", text, s.String(), err, want)
		}
	}
}

func TestTypesThatShareACommandTakeOneForm(t *testing.T) {
	t.Parallel()
	typ := func(response, note string) *ItemType {
		return &ItemType{
			Open:     ItemOpen{Restrict: Actors{ActorAny}},
			Response: response,
			Outcomes: map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}, Command: "saw", Note: note}},
		}
	}
	for _, tc := range []struct {
		name  string
		other *ItemType
		want  bool
	}{
		{"the same form", typ("", ""), true},
		{"a required note", typ("", ItemNoteRequired), false},
		{"an answer", typ(ItemResponseText, ""), false},
	} {
		p := &Profile{Items: map[string]*ItemType{"a": typ("", ""), "b": tc.other}}
		err := errors.Join(p.validateItems()...)
		if got := err == nil; got != tc.want {
			t.Errorf("%s: validateItems = %v", tc.name, err)
		}
		if !tc.want && err != nil && !strings.Contains(err.Error(), "the same form") {
			t.Errorf("%s: validateItems = %v, want the same form", tc.name, err)
		}
	}
}
