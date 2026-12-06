package board

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// synthSessionEvent builds a session.* event with an explicit actor and
// time, for a table test that folds a chosen sequence directly instead of
// driving it through the hook plumbing: [eventlog.New] leaves Time zero and
// Actor empty, since the log itself sets both when it appends an event.
func synthSessionEvent(t *testing.T, typ, actor string, at time.Time) eventlog.Event {
	t.Helper()
	e, err := eventlog.New(typ, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = actor
	e.Time = at
	return e
}

// TestUnwatchedSince covers unwatchedSince's own rule directly: for the
// coordinator (the one watching agent type [watchProfile] declares), the
// line shows only while its most recent turn-end event (session.started,
// session.stopped, session.ended or session.unwatched) is a
// session.unwatched, and only while no wait of that type is live.
func TestUnwatchedSince(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 9, 20, 16, 59, 0, 0, time.UTC)

	cases := []struct {
		name      string
		events    []string
		liveWait  bool
		wantShown bool
	}{
		{
			name:      "unwatched then nothing",
			events:    []string{TypeSessionUnwatched},
			wantShown: true,
		},
		{
			name:      "unwatched then a later stopped",
			events:    []string{TypeSessionUnwatched, TypeSessionStopped},
			wantShown: false,
		},
		{
			name:      "unwatched then a later started",
			events:    []string{TypeSessionUnwatched, TypeSessionStarted},
			wantShown: false,
		},
		{
			name:      "no unwatched",
			events:    []string{TypeSessionStarted, TypeSessionStopped},
			wantShown: false,
		},
		{
			name:      "unwatched and a live wait",
			events:    []string{TypeSessionUnwatched},
			liveWait:  true,
			wantShown: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := watchProject(t)
			var events []eventlog.Event
			at := t0
			for _, typ := range c.events {
				events = append(events, synthSessionEvent(t, typ, "coordinator", at))
				at = at.Add(time.Hour)
			}
			s, err := Fold(events)
			if err != nil {
				t.Fatal(err)
			}

			if c.liveWait {
				stop, err := p.RecordWait(Actor{Name: "coordinator", Session: "s-live"})
				if err != nil {
					t.Fatal(err)
				}
				defer stop()
			}

			since := mustUnwatchedSince(t, p, s)
			gotSince, has := since["coordinator"]
			live, err := p.LiveWaitForAgent("coordinator")
			if err != nil {
				t.Fatal(err)
			}
			shown := has && !live
			if shown != c.wantShown {
				t.Fatalf("shown = %v, want %v (since = %v, live = %v)", shown, c.wantShown, since, live)
			}
			if shown && !gotSince.Equal(t0) {
				t.Errorf("since = %v, want %v: the time of the session.unwatched event", gotSince, t0)
			}
		})
	}
}

// TestUnwatchedAgreesBetweenBoardMdAndNeedsYouView proves acceptance
// criterion 2: whatever unwatchedSince decides for a state, the rendered
// BOARD.md ([Project.needsYou]) and the dashboard's own
// [Project.NeedsYouView] show the same thing, since both filter the same
// map by the same live-wait check.
func TestUnwatchedAgreesBetweenBoardMdAndNeedsYouView(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 9, 20, 16, 59, 0, 0, time.UTC)

	cases := []struct {
		name   string
		events []string
	}{
		{"unwatched only", []string{TypeSessionUnwatched}},
		{"unwatched then a later started", []string{TypeSessionUnwatched, TypeSessionStarted}},
		{"unwatched then a later stopped", []string{TypeSessionUnwatched, TypeSessionStopped}},
		{"no unwatched", []string{TypeSessionStarted, TypeSessionStopped}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := watchProject(t)
			var events []eventlog.Event
			at := t0
			for _, typ := range c.events {
				events = append(events, synthSessionEvent(t, typ, "coordinator", at))
				at = at.Add(time.Hour)
			}
			s, err := Fold(events)
			if err != nil {
				t.Fatal(err)
			}

			board := mustNeedsYou(t, p, s)
			view := mustNeedsYouView(t, p, s)

			boardShows := strings.Contains(board, "### Unwatched")
			viewShows := len(view.Unwatched) == 1
			if boardShows != viewShows {
				t.Fatalf("board shows Unwatched = %v, view shows it = %v", boardShows, viewShows)
			}
			if viewShows {
				want := fmt.Sprintf("since %s", stamp(view.Unwatched[0].Since))
				if !strings.Contains(board, want) {
					t.Errorf("board = %q, want it to contain %q", board, want)
				}
			}
		})
	}
}
