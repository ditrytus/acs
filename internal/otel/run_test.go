package otel

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	// failLogsFrom, when above zero, refuses the log request of that number
	// and every one after it.
	failLogsFrom  int
	logRequests   int
	failSpansFrom int
	spanRequests  int
	// categories holds the acs.status.category of each span, by name.
	categories map[string]string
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
			r.logRequests++
			if r.fail || (r.failLogsFrom > 0 && r.logRequests >= r.failLogsFrom) {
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
		r.spanRequests++
		if r.fail || (r.failSpansFrom > 0 && r.spanRequests >= r.failSpansFrom) {
			http.Error(w, "refused", http.StatusBadRequest)
			return
		}
		for _, rs := range msg.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					r.names = append(r.names, s.Name)
					for _, a := range s.Attributes {
						if a.Key == "acs.status.category" {
							if r.categories == nil {
								r.categories = map[string]string{}
							}
							r.categories[s.Name] = a.Value.GetStringValue()
						}
					}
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
	if got := r.got(); !slices.Equal(got, []string{"draft", "done", "D-1"}) {
		t.Fatalf("first run sent %q, want the stay, the final stay, then the root", got)
	}
	if cursor, _ := p.ReadOtelCursor(); cursor != 3 {
		t.Errorf("cursor = %d, want the sequence of the last closing event", cursor)
	}

	var quiet bytes.Buffer
	if err := Run(context.Background(), p, x, RunOptions{Once: true, Out: &quiet}); err != nil {
		t.Fatal(err)
	}
	if quiet.Len() != 0 {
		t.Errorf("a run without --replay printed %q, want nothing", quiet.String())
	}
	if got := len(r.got()); got != 3 {
		t.Errorf("a second run sent %d spans in all, want no more than 3", got)
	}

	var out bytes.Buffer
	if err := Run(context.Background(), p, x, RunOptions{Once: true, Replay: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "sending the whole history now; a store that already holds it will count every span twice in its metrics") {
		t.Errorf("a replay printed %q, want the warning", out.String())
	}
	if got := len(r.got()); got != 6 {
		t.Errorf("a replay sent %d spans in all, want the history again (6)", got)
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

func TestRunSendsLogsInWindowsAndMovesTheCursorWithEach(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	const notes = batchSize + 44
	appendEvents(t, p, func(l *log) {
		l.created("D-1", board.TaskCreated{Title: "x"})
		for range notes {
			l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "n"})
		}
		l.moved("D-1", "draft", "done", "drop")
	})
	x := exporterWith(t, p, r.URL, true)

	r.mu.Lock()
	r.failLogsFrom = 2
	r.mu.Unlock()
	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err == nil {
		t.Fatal("Run succeeded although the second request was refused")
	}
	// The first request holds the first batchSize records, and the spans
	// that closed up to the last of them: none, the stay closes at the end.
	cursor, _ := p.ReadOtelCursor()
	events, _ := p.Log.ReadAll()
	want := events[batchSize].Seq() // the project's own first event shifts nothing: records start at the task's creation
	if got := len(r.gotLogs()); got != batchSize || cursor != want {
		t.Fatalf("after the refusal: %d records and cursor %d, want %d and %d", got, cursor, batchSize, want)
	}

	r.mu.Lock()
	r.failLogsFrom = 0
	r.mu.Unlock()
	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(r.gotLogs()); got != notes+2 {
		t.Errorf("records = %d, want %d: every event once", got, notes+2)
	}
	if got := slices.Compact(slices.Sorted(slices.Values(r.got()))); !slices.Equal(got, []string{"D-1", "done", "draft"}) {
		t.Errorf("spans = %q, want the stay, the final stay and the root", got)
	}
}

func TestRunKeepsSpansOfOneEventInOneWindow(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)
	appendEvents(t, p, func(l *log) {
		l.created("D-0", board.TaskCreated{})
		l.moved("D-0", "draft", "new", "release") // two spans, so the triples below straddle the window
		l.moved("D-0", "new", "in-development", "start")
		for i := 1; i <= batchSize/3; i++ {
			id := fmt.Sprintf("D-%d", i)
			l.created(id, board.TaskCreated{})
			l.moved(id, "draft", "done", "drop") // closes the stay, the final stay and the root on one event
		}
	})
	events, _ := p.Log.ReadAll()
	tieSeq := events[len(events)-1].Seq()
	x := exporter(t, p, r.URL)
	r.mu.Lock()
	r.failSpansFrom = 2
	r.mu.Unlock()
	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err == nil {
		t.Fatal("Run succeeded although the second request was refused")
	}
	if cursor, _ := p.ReadOtelCursor(); cursor >= tieSeq || len(r.got()) != batchSize-2 {
		t.Errorf("after the refusal: cursor %d and %d spans, want the first window to stop before the three spans that end at %d", cursor, len(r.got()), tieSeq)
	}
	r.mu.Lock()
	r.failSpansFrom = 0
	r.mu.Unlock()
	if err := Run(context.Background(), p, x, RunOptions{Once: true}); err != nil {
		t.Fatal(err)
	}
	if got := len(r.got()); got != 2+3*(batchSize/3) {
		t.Errorf("spans = %d, want every span once", got)
	}
}

// follow runs a following exporter on p while during runs, and returns what
// it printed.
func follow(t *testing.T, p *board.Project, r *receiver, during func(waitFor func(spans int))) string {
	t.Helper()
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	x := exporter(t, p, r.URL)
	go func() { done <- Run(ctx, p, x, RunOptions{Out: &out}) }()

	during(func(spans int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for len(r.got()) < spans && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if got := len(r.got()); got != spans {
			t.Fatalf("the receiver got %d spans, want %d", got, spans)
		}
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func released(id, workflow string) func(l *log) {
	return func(l *log) {
		l.add(board.TypeTaskCreated, id, "human", board.TaskCreated{ID: id, Workflow: workflow, Type: "feature", Status: "draft"})
		l.moved(id, "draft", "new", "release")
	}
}

func TestRunNamesAnUnknownWorkflowOnce(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)

	out := follow(t, p, r, func(waitFor func(int)) {
		appendEvents(t, p, released("D-1", "gone"))
		waitFor(1)
		appendEvents(t, p, released("D-2", "gone"))
		waitFor(2)
	})

	want := "acs otel: task D-1: the profile has no workflow \"gone\"; its spans have no status category or owner\n"
	if out != want {
		t.Errorf("printed %q, want %q", out, want)
	}
}

func TestRunKeepsTheLastGoodProjectAndSaysWhyOnce(t *testing.T) {
	r := newReceiver(t)
	p := runProject(t)

	out := follow(t, p, r, func(waitFor func(int)) {
		appendEvents(t, p, released("D-1", "delivery"))
		waitFor(1)
		if err := os.WriteFile(filepath.Join(p.Root, board.ConfigFile), []byte("nonsense: true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		appendEvents(t, p, released("D-2", "delivery"))
		waitFor(2)
		appendEvents(t, p, released("D-3", "delivery"))
		waitFor(3)
	})

	if strings.Count(out, "keeping the last good one") != 1 {
		t.Errorf("printed %q, want the reason of the failed reload once", out)
	}
}

// ownProfileProject returns a project with a profile file of its own, and a
// function that adds the workflow "extra" to that file.
func ownProfileProject(t *testing.T) (*board.Project, func()) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	const profile = `profile: t
agents: {coordinator: {model: opus, watch: true}}
task_types: {feature: delivery}
workflows:
  delivery: &w
    initial: draft
    statuses:
      draft: {category: todo, owner: human, needs: "Shape it."}
      new:   {category: todo, owner: coordinator}
      done:  {category: done, final: true}
    transitions:
      release: {from: draft, to: new, restrict: human}
      drop:    {from: new, to: done, restrict: human}
`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(profile)
	p, err := board.Init(t.TempDir(), board.Config{Name: "demo", Prefix: "D", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, func() { write(profile + "  extra: *w\n") }
}

func TestRunDerivesWithTheWorkflowThatTheProfileGains(t *testing.T) {
	r := newReceiver(t)
	p, gain := ownProfileProject(t)

	out := follow(t, p, r, func(waitFor func(int)) {
		appendEvents(t, p, released("D-1", "delivery"))
		waitFor(1)
		gain()
		appendEvents(t, p, func(l *log) {
			l.add(board.TypeTaskCreated, "D-2", "human", board.TaskCreated{ID: "D-2", Workflow: "extra", Type: "feature", Status: "new"})
			l.moved("D-2", "new", "done", "drop")
		})
		waitFor(4)
	})

	if got := r.categories["new"]; got != "todo" || out != "" {
		t.Errorf("category %q and printed %q, want the category of the gained workflow and no line", got, out)
	}
}

func TestRunSeesAProfileChangedAfterTheCallerLoadedIt(t *testing.T) {
	r := newReceiver(t)
	p, gain := ownProfileProject(t)
	gain()
	appendEvents(t, p, released("D-1", "extra"))

	if err := Run(context.Background(), p, exporter(t, p, r.URL), RunOptions{Once: true, Out: io.Discard}); err != nil {
		t.Fatal(err)
	}

	if got := r.categories["draft"]; got != "todo" {
		t.Errorf("category %q, want that of the gained workflow", got)
	}
}
