package board

import (
	"reflect"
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
	legacy := map[string]string{profile.LegacyAssumption: "default"}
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := translate(tc.in, legacy)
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
