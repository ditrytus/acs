package board

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// old returns an event of an earlier version, with the metadata that the
// translation must keep.
func old(t *testing.T, short string, data any) eventlog.Event {
	t.Helper()
	e, err := eventlog.New(short, "T-1", data)
	if err != nil {
		t.Fatal(err)
	}
	e.ID, e.Source, e.Sequence = "id", "/acs/t", "0000000009"
	e.Time = time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	e.Actor, e.ActorSession = "developer", "s1"
	return e
}

func TestEachOldAssumptionEventIsTranslated(t *testing.T) {
	t.Parallel()
	legacy := map[string]string{profile.LegacyAssumption: "default", profile.LegacyQuestion: "doubt"}
	for _, tc := range []struct {
		name string
		in   eventlog.Event
		typ  string
		want []any
	}{
		{"assumed", old(t, TypeTaskAssumed, TaskAssumed{Text: "A"}), TypeItemOpened,
			[]any{&ItemOpened{Type: "default", Args: map[string]string{"text": "A"}}}},
		{"acked", old(t, TypeTaskAssumptionAcked, TaskAssumptionAcked{Sequences: []int{3, 5}}), TypeItemClosed,
			[]any{&ItemClosed{Item: 3, Outcome: "acknowledge"}, &ItemClosed{Item: 5, Outcome: "acknowledge"}}},
		{"rejected", old(t, TypeTaskAssumptionRejected, TaskAssumptionRejected{Sequence: 3, Note: "no"}), TypeItemClosed,
			[]any{&ItemClosed{Item: 3, Outcome: "reject", Note: "no"}}},
		{"withdrawn", old(t, TypeTaskAssumptionWithdrawn, TaskAssumptionWithdrawn{Sequence: 3, Note: "old"}), TypeItemClosed,
			[]any{&ItemClosed{Item: 3, Outcome: "withdraw", Note: "old"}}},
		{"asked", old(t, TypeTaskAsked, TaskAsked{Kind: profile.InterruptDecision, From: "in-progress", To: "awaiting-decision", Question: "Q"}), TypeItemOpened,
			[]any{&ItemOpened{Type: "doubt", Args: map[string]string{"text": "Q"}}}},
		{"answered", old(t, TypeTaskAnswered, TaskAnswered{From: "awaiting-decision", To: "in-progress", Answer: "A"}), TypeItemClosed,
			[]any{&ItemClosed{Item: 4, Outcome: "answer", Note: "A"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := translate(tc.in, &Task{ID: "T-1", Status: "in-progress", Items: []*Item{{Seq: 4, Type: "doubt"}, {Seq: 6, Type: "default"}}}, legacy)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("translate gave %d events, want %d", len(got), len(tc.want))
			}
			for i, e := range got {
				data := reflect.New(reflect.TypeOf(tc.want[i]).Elem()).Interface()
				if err := e.DecodeData(data); err != nil {
					t.Fatal(err)
				}
				if e.ShortType() != tc.typ || !reflect.DeepEqual(data, tc.want[i]) {
					t.Errorf("event %d = %s %+v, want %s %+v", i, e.ShortType(), data, tc.typ, tc.want[i])
				}
				if e.Seq() != 9 || !e.Time.Equal(tc.in.Time) || e.Actor != "developer" || e.ActorSession != "s1" || e.Subject != "T-1" {
					t.Errorf("event %d lost the metadata of the old event: %+v", i, e)
				}
			}
		})
	}
}

func TestAnOldAssumptionWithNoLegacyMapStopsTheFold(t *testing.T) {
	t.Parallel()
	events, err := eventlog.Open("testdata/assumptions/before-withdraw.log").ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	_, err = Fold(events)
	if err == nil || !strings.Contains(err.Error(), "old assumption events") {
		t.Fatalf("Fold = %v, want an error that names the old assumption events", err)
	}
}

// The log holds an answered question, a wait on a task that its answer ended, a
// question with a deferred return, an open question, and a move out of the
// interrupt status, by a transition that a profile could declare.
func TestAnOldLogOfQuestionsFoldsToItemsOnTasksThatDidNotMove(t *testing.T) {
	t.Parallel()
	events, err := eventlog.Open("testdata/questions/before-items.log").ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	s, err := foldWith(map[string]string{profile.LegacyQuestion: "question"}, events)
	if err != nil {
		t.Fatal(err)
	}
	task := s.Tasks["T-1"]
	if task.Status != "in-progress" || task.ReturnTo != "" {
		t.Errorf("task = %s, returning to %q; want in-progress and no return", task.Status, task.ReturnTo)
	}
	var got []string
	for _, i := range task.Items {
		got = append(got, fmt.Sprintf("%s %q %q %q", i.Type, i.Text(), i.Outcome, i.Note))
	}
	want := []string{
		`question "which colour?" "answer" "green"`,
		`question "which size?" "answer" "large"`,
		`question "which port?" "" ""`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}

	left := s.Tasks["T-3"]
	if left.Status != "dropped" || len(left.Items) != 1 || left.Items[0].Outcome != "withdraw" || left.Items[0].ClosedBy != "human" {
		t.Errorf("the task that left its question = %s, items %+v; want dropped and the question withdrawn by the human", left.Status, left.Items)
	}

	if _, err := Fold(events); err == nil || !strings.Contains(err.Error(), "add `legacy: {question: TYPE}`") {
		t.Errorf("fold with no legacy map = %v", err)
	}
}
