package board

import (
	"strings"
	"testing"
)

func mustParseWhere(t *testing.T, raw string) WhereFilter {
	t.Helper()
	f, err := ParseWhere(raw)
	if err != nil {
		t.Fatalf("ParseWhere(%q) err = %v", raw, err)
	}
	return f
}

func TestParseWhereSplitsKeyOpValue(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw     string
		key, op string
		values  []string
	}{
		{"status=review", "status", "=", []string{"review"}},
		{"owner!=human", "owner", "!=", []string{"human"}},
		{"title~hook", "title", "~", []string{"hook"}},
		{"status=draft,proposed", "status", "=", []string{"draft", "proposed"}},
		{"title~a=b", "title", "~", []string{"a=b"}},
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			f := mustParseWhere(t, c.raw)
			if f.Key != c.key || f.Op != c.op || strings.Join(f.Values, ",") != strings.Join(c.values, ",") {
				t.Errorf("ParseWhere(%q) = %+v, want key=%s op=%s values=%v", c.raw, f, c.key, c.op, c.values)
			}
		})
	}
}

func TestParseWhereRejectsAClauseWithNoOperator(t *testing.T) {
	t.Parallel()
	if _, err := ParseWhere("status"); err == nil {
		t.Fatal("want an error for a clause with no operator")
	}
}

func TestParseWhereRejectsAnUnknownKey(t *testing.T) {
	t.Parallel()
	_, err := ParseWhere("nope=1")
	if err == nil {
		t.Fatal("want an error for an unknown key")
	}
	for _, k := range WhereKeys {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q does not list key %q", err, k)
		}
	}
}

func TestParseWhereRejectsContainsOnOpenBlockers(t *testing.T) {
	t.Parallel()
	if _, err := ParseWhere("open_blockers~true"); err == nil {
		t.Fatal("want an error: open_blockers does not support ~")
	}
}

func TestWhereFilterMatchScalar(t *testing.T) {
	t.Parallel()
	v := TaskView{Status: "review", Owner: "human", Title: "acs list --where: hooks"}

	cases := []struct {
		raw  string
		want bool
	}{
		{"status=review", true},
		{"status=done", false},
		{"status=done,review", true}, // OR
		{"status!=review", false},
		{"status!=done", true},
		{"title~hook", true},
		{"title~missing", false},
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			f := mustParseWhere(t, c.raw)
			got, err := f.Match(v)
			if err != nil {
				t.Fatalf("Match err = %v", err)
			}
			if got != c.want {
				t.Errorf("Match(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
}

func TestWhereFilterMatchPriority(t *testing.T) {
	t.Parallel()
	one := 1
	withPriority := TaskView{Priority: &one}
	withNone := TaskView{}

	cases := []struct {
		raw          string
		want, wantNo bool
	}{
		{"priority=1", true, false},
		{"priority=2", false, false},
		{"priority=none", false, true},
		{"priority!=1", false, true},
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			f := mustParseWhere(t, c.raw)
			got, err := f.Match(withPriority)
			if err != nil {
				t.Fatalf("Match err = %v", err)
			}
			if got != c.want {
				t.Errorf("Match(%q, priority 1) = %v, want %v", c.raw, got, c.want)
			}
			gotNo, err := f.Match(withNone)
			if err != nil {
				t.Fatalf("Match err = %v", err)
			}
			if gotNo != c.wantNo {
				t.Errorf("Match(%q, no priority) = %v, want %v", c.raw, gotNo, c.wantNo)
			}
		})
	}
}

func TestWhereFilterMatchListField(t *testing.T) {
	t.Parallel()
	v := TaskView{BlockedBy: []string{"ACS-20", "ACS-21"}}

	cases := []struct {
		raw  string
		want bool
	}{
		{"blocked_by=ACS-20", true}, // any element matches
		{"blocked_by=ACS-99", false},
		{"blocked_by=ACS-99,ACS-21", true}, // OR across values
		{"blocked_by!=ACS-20", false},      // an element does equal ACS-20
		{"blocked_by!=ACS-99", true},       // no element equals ACS-99
		{"blocked_by~ACS-2", true},         // contains, any element
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			f := mustParseWhere(t, c.raw)
			got, err := f.Match(v)
			if err != nil {
				t.Fatalf("Match err = %v", err)
			}
			if got != c.want {
				t.Errorf("Match(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
}

func TestWhereFilterMatchListFieldAgainstNoElements(t *testing.T) {
	t.Parallel()
	v := TaskView{} // no blockers at all

	if got, _ := mustParseWhere(t, "blocked_by=ACS-1").Match(v); got {
		t.Error("blocked_by=ACS-1 must not match a task with no blockers")
	}
	if got, _ := mustParseWhere(t, "blocked_by!=ACS-1").Match(v); !got {
		t.Error("blocked_by!=ACS-1 must match a task with no blockers")
	}
}

// TestWhereFilterMatchesHasLinkAgainstTheKindsOfATasksLinks checks has_link
// against the kinds of [Project.LinkTask]'s links, via [Project.TaskView].
func TestWhereFilterMatchesHasLinkAgainstTheKindsOfATasksLinks(t *testing.T) {
	t.Parallel()
	linked := TaskView{ID: "T-1", Links: map[string]string{"pr": "https://example.com/pr/1"}}
	unlinked := TaskView{ID: "T-2"}

	if got, _ := mustParseWhere(t, "has_link=pr").Match(linked); !got {
		t.Error("has_link=pr must match a task with a pr link")
	}
	if got, _ := mustParseWhere(t, "has_link=pr").Match(unlinked); got {
		t.Error("has_link=pr must not match a task with no links")
	}
	if got, _ := mustParseWhere(t, "has_link=issue").Match(linked); got {
		t.Error("has_link=issue must not match a task with only a pr link")
	}
	if got, _ := mustParseWhere(t, "has_link!=pr").Match(linked); got {
		t.Error("has_link!=pr must not match a task with a pr link")
	}
	if got, _ := mustParseWhere(t, "has_link!=pr").Match(unlinked); !got {
		t.Error("has_link!=pr must match a task with no links")
	}
}

func TestWhereFilterMatchOpenBlockers(t *testing.T) {
	t.Parallel()
	open := TaskView{BlockedBy: []string{"ACS-20", "ACS-21"}, WaitsFor: []string{"ACS-20"}}
	closed := TaskView{BlockedBy: []string{"ACS-20"}, WaitsFor: nil}
	none := TaskView{}

	cases := []struct {
		name string
		v    TaskView
		raw  string
		want bool
	}{
		{"open blocker, =true", open, "open_blockers=true", true},
		{"open blocker, =false", open, "open_blockers=false", false},
		{"no open blocker, =false", closed, "open_blockers=false", true},
		{"no open blocker, =true", closed, "open_blockers=true", false},
		{"no blockers at all, =false", none, "open_blockers=false", true},
		{"open blocker, !=true", open, "open_blockers!=true", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := mustParseWhere(t, c.raw).Match(c.v)
			if err != nil {
				t.Fatalf("Match err = %v", err)
			}
			if got != c.want {
				t.Errorf("Match(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
}

func TestWhereFilterMatchOpenBlockersRejectsAnInvalidValue(t *testing.T) {
	t.Parallel()
	_, err := mustParseWhere(t, "open_blockers=maybe").Match(TaskView{})
	if err == nil {
		t.Fatal("want an error for open_blockers=maybe")
	}
}

func TestMatchesAllWhereIsAnAND(t *testing.T) {
	t.Parallel()
	v := TaskView{Status: "review", Owner: "human"}
	filters := []WhereFilter{
		mustParseWhere(t, "status=review"),
		mustParseWhere(t, "owner=human"),
	}
	got, err := MatchesAllWhere(filters, v)
	if err != nil {
		t.Fatalf("MatchesAllWhere err = %v", err)
	}
	if !got {
		t.Fatal("want both filters to match")
	}

	filters = append(filters, mustParseWhere(t, "owner=coordinator"))
	got, err = MatchesAllWhere(filters, v)
	if err != nil {
		t.Fatalf("MatchesAllWhere err = %v", err)
	}
	if got {
		t.Fatal("want the third filter to fail the AND")
	}
}

func mustParseLabelFilter(t *testing.T, raw string) LabelFilter {
	t.Helper()
	f, err := ParseLabelFilter(raw)
	if err != nil {
		t.Fatalf("ParseLabelFilter(%q) err = %v", raw, err)
	}
	return f
}

func TestParseLabelFilterSplitsNameAndValue(t *testing.T) {
	t.Parallel()
	f := mustParseLabelFilter(t, "initiative=acs-96")
	if f.Name != "initiative" || f.Value != "acs-96" || f.Any {
		t.Errorf("ParseLabelFilter = %+v", f)
	}
	f = mustParseLabelFilter(t, "initiative")
	if f.Name != "initiative" || !f.Any {
		t.Errorf("ParseLabelFilter = %+v, want Any", f)
	}
}

func TestParseLabelFilterRejectsABadName(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"Bad=x", "1nit=x", ""} {
		if _, err := ParseLabelFilter(raw); err == nil {
			t.Errorf("ParseLabelFilter(%q) must be refused", raw)
		}
	}
}

func TestLabelFilterMatch(t *testing.T) {
	t.Parallel()
	v := TaskView{Labels: map[string]string{"initiative": "acs-96"}}
	if !mustParseLabelFilter(t, "initiative=acs-96").Match(v) {
		t.Error("NAME=VALUE must match the exact value")
	}
	if mustParseLabelFilter(t, "initiative=other").Match(v) {
		t.Error("NAME=VALUE must not match a different value")
	}
	if !mustParseLabelFilter(t, "initiative").Match(v) {
		t.Error("NAME alone must match any value")
	}
	if mustParseLabelFilter(t, "repo").Match(v) {
		t.Error("a name the task does not carry must not match")
	}
}

// TestMatchesAllLabelsIsAnAND proves acceptance criterion 1: a filter with
// two labels lists only tasks that carry both.
func TestMatchesAllLabelsIsAnAND(t *testing.T) {
	t.Parallel()
	v := TaskView{Labels: map[string]string{"initiative": "acs-96", "repo": "acs"}}
	both := []LabelFilter{mustParseLabelFilter(t, "initiative=acs-96"), mustParseLabelFilter(t, "repo=acs")}
	if !MatchesAllLabels(both, v) {
		t.Fatal("want both labels to match")
	}

	oneWrong := []LabelFilter{mustParseLabelFilter(t, "initiative=acs-96"), mustParseLabelFilter(t, "repo=other")}
	if MatchesAllLabels(oneWrong, v) {
		t.Fatal("want the second filter to fail the AND")
	}

	onlyOneLabel := TaskView{Labels: map[string]string{"initiative": "acs-96"}}
	if MatchesAllLabels(both, onlyOneLabel) {
		t.Fatal("want a task with only one of the two labels excluded")
	}
}
