package profile

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateItems(t *testing.T) {
	t.Parallel()
	outcome := map[string]ItemOutcome{"seen": {Restrict: Actors{ActorHuman}}}
	remark := func(change func(*ItemType)) *ItemType {
		it := &ItemType{Open: ItemOpen{Restrict: Actors{ActorAny}}, Outcomes: outcome}
		change(it)
		return it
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
		{"a response", "remark", func(t *ItemType) { t.Response = "choice" }, nil, "not implemented"},
		{"a kind of legacy", "remark", func(*ItemType) {}, map[string]string{"question": "remark"}, "not implemented"},
		{"legacy names no type", "remark", func(*ItemType) {}, map[string]string{LegacyAssumption: "gone"}, "not a type"},
		{"legacy names a type with other outcomes", "remark", func(*ItemType) {}, map[string]string{LegacyAssumption: "remark"}, `no outcome "acknowledge"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &Profile{Items: map[string]*ItemType{tc.typ: remark(tc.change)}, Legacy: tc.legacy}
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
