package otel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	logcollector "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// A receiver is an OTLP/HTTP endpoint that records the names of the spans it got.
type receiver struct {
	*httptest.Server
	mu    sync.Mutex
	names []string
	logs  []string
	fail  bool
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		if req.URL.Path == "/v1/logs" {
			var logs logcollector.ExportLogsServiceRequest
			if err := proto.Unmarshal(body, &logs); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.fail {
				http.Error(w, "refused", http.StatusBadRequest)
				return
			}
			for _, rl := range logs.ResourceLogs {
				for _, sl := range rl.ScopeLogs {
					for _, rec := range sl.LogRecords {
						r.logs = append(r.logs, rec.Body.GetStringValue())
					}
				}
			}
			w.Header().Set("Content-Type", "application/x-protobuf")
			return
		}
		var msg collector.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &msg); err != nil || req.URL.Path != "/v1/traces" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail {
			http.Error(w, "refused", http.StatusBadRequest)
			return
		}
		for _, rs := range msg.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					r.names = append(r.names, s.Name)
				}
			}
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.names)
}

func (r *receiver) gotLogs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.logs)
}

func runProject(t *testing.T) *board.Project {
	t.Helper()
	profilePath, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := board.Init(t.TempDir(), board.Config{Name: "demo", Prefix: "D", Profile: profilePath, Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	p.Profile = testProject().Profile
	return p
}

// append records events on the log of p.
func appendEvents(t *testing.T, p *board.Project, build func(l *log)) {
	t.Helper()
	var l log
	build(&l)
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		out := make([]eventlog.Event, len(l.events))
		for i, e := range l.events {
			e.Sequence, e.Time = "", time.Time{}
			out[i] = e
		}
		return out, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func exporter(t *testing.T, p *board.Project, url string) *Exporter {
	t.Helper()
	return exporterWith(t, p, url, false)
}

func exporterWith(t *testing.T, p *board.Project, url string, logs bool) *Exporter {
	t.Helper()
	x, err := NewExporter(context.Background(), p, Endpoint{URL: url + "/v1/traces", LogsURL: url + "/v1/logs"}, logs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Shutdown(context.Background()) })
	return x
}

func finishedTask(l *log) {
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.moved("D-1", "draft", "done", "drop")
}

func TestRunOnceExportsOnlyWhatIsPending(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	appendEvents(t, p, finishedTask)
	x := exporter(t, p, r.URL)

	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := r.got(); !slices.Equal(got, []string{"draft", "D-1"}) {
		t.Fatalf("first run sent %q, want the stay, then the root", got)
	}
	if cursor, _ := p.ReadOtelCursor(); cursor != 3 {
		t.Errorf("cursor = %d, want the sequence of the last closing event", cursor)
	}

	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(r.got()); got != 2 {
		t.Errorf("a second run sent %d spans in all, want no more than 2", got)
	}

	if err := Run(context.Background(), p, x, RunOptions{Once: true, Replay: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(r.got()); got != 4 {
		t.Errorf("a replay sent %d spans in all, want the history again (4)", got)
	}
}

func TestRunOnEmptyLogSendsNothing(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)

	if err := Run(context.Background(), p, exporter(t, p, r.URL), RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := r.got(); len(got) != 0 {
		t.Errorf("sent %q from a log with no task", got)
	}
}

func TestRunKeepsTheCursorWhenTheExportFails(t *testing.T) {
	r := newReceiver(t)
	r.fail = true
	p := runProject(t)
	appendEvents(t, p, finishedTask)

	if err := Run(context.Background(), p, exporter(t, p, r.URL), RunOptions{Once: true}); err == nil {
		t.Fatal("a refused export must be an error")
	}
	if cursor, _ := p.ReadOtelCursor(); cursor != 0 {
		t.Errorf("cursor = %d after a failed export, want 0: the spans are still pending", cursor)
	}
}

func TestRunFollowsTheLog(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	appendEvents(t, p, func(l *log) { l.created("D-1", board.TaskCreated{}) })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, p, exporter(t, p, r.URL), RunOptions{}) }()

	appendEvents(t, p, func(l *log) { l.moved("D-1", "draft", "new", "release") })

	deadline := time.Now().Add(5 * time.Second)
	for len(r.got()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := r.got(); !slices.Equal(got, []string{"draft"}) {
		t.Errorf("sent %q, want the draft stay the moment it closed", got)
	}
}

func TestRunSendsLogRecordsOnceAndKeepsTheCursorOnFailure(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	appendEvents(t, p, func(l *log) {
		l.created("D-1", board.TaskCreated{Title: "x"})
		l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "n"})
	})
	x := exporterWith(t, p, r.URL, true)

	r.mu.Lock()
	r.fail = true
	r.mu.Unlock()
	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err == nil {
		t.Fatal("Run succeeded against a refusing receiver")
	}
	if cursor, _ := p.ReadOtelCursor(); cursor != 0 {
		t.Fatalf("cursor = %d after a failed export, want 0", cursor)
	}

	r.mu.Lock()
	r.fail = false
	r.mu.Unlock()
	for range 2 {
		if err := Run(context.Background(), p, x, RunOptions{Once: true}); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.gotLogs(); !slices.Equal(got, []string{"task.created", "task.noted"}) {
		t.Errorf("log records = %q, want each event once", got)
	}
	if cursor, _ := p.ReadOtelCursor(); cursor != 3 {
		t.Errorf("cursor = %d, want the sequence of the last event, 3", cursor)
	}
}

func TestRunSendsNoLogRecordWithLogsOff(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	appendEvents(t, p, func(l *log) { l.created("D-1", board.TaskCreated{Title: "x"}) })
	if err := Run(context.Background(), p, exporter(t, p, r.URL), RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := r.gotLogs(); len(got) != 0 {
		t.Errorf("log records = %q, want none", got)
	}
}
