package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

type changesBody struct {
	Full  bool              `json:"full"`
	Tasks []json.RawMessage `json:"tasks"`
	Gone  []string          `json:"gone"`
}

func (b changesBody) ids(t *testing.T) []string {
	t.Helper()
	ids := []string{}
	for _, raw := range b.Tasks {
		ids = append(ids, taskID(t, raw))
	}
	slices.Sort(ids)
	return ids
}

func taskID(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v.ID
}

func getOK(t *testing.T, s *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	freshPrompts(s.hub, s.routes()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body)
	}
	return rec
}

// A listReader holds what a client of `GET /api/tasks` keeps between two
// reads: the views it has, and the sequence and epoch of its last answer.
type listReader struct {
	since, epoch string
	views        map[string]json.RawMessage
}

func readList(t *testing.T, s *Server) *listReader {
	t.Helper()
	rec := getOK(t, s, "/api/tasks")
	var items []json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	r := &listReader{since: rec.Header().Get("X-Acs-Sequence"), epoch: rec.Header().Get("X-Acs-Epoch"), views: map[string]json.RawMessage{}}
	for _, raw := range items {
		r.views[taskID(t, raw)] = raw
	}
	return r
}

func changes(t *testing.T, s *Server, query string) (changesBody, *httptest.ResponseRecorder) {
	t.Helper()
	rec := getOK(t, s, "/api/tasks?"+query)
	var b changesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%s: %v: %s", query, err, rec.Body)
	}
	return b, rec
}

// poll asks for what changed since the reader's last answer, and folds the
// answer into the reader.
func (r *listReader) poll(t *testing.T, s *Server) changesBody {
	t.Helper()
	b, rec := changes(t, s, "since="+r.since+"&epoch="+r.epoch)
	if b.Full {
		r.views = map[string]json.RawMessage{}
	}
	for _, id := range b.Gone {
		delete(r.views, id)
	}
	for _, raw := range b.Tasks {
		r.views[taskID(t, raw)] = raw
	}
	r.since, r.epoch = rec.Header().Get("X-Acs-Sequence"), rec.Header().Get("X-Acs-Epoch")
	return b
}

// checkMatchesFull fails unless the reader holds what a full list holds now.
func (r *listReader) checkMatchesFull(t *testing.T, s *Server, step string) {
	t.Helper()
	full := readList(t, s)
	if len(full.views) != len(r.views) {
		t.Errorf("%s: the reader holds %d tasks, the full list %d", step, len(r.views), len(full.views))
	}
	for id, want := range full.views {
		if got := compact(t, r.views[id]); got != compact(t, want) {
			t.Errorf("%s: %s differs from the full list\ngot  %s\nwant %s", step, id, got, compact(t, want))
		}
	}
}

func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v any
	if len(raw) == 0 {
		return ""
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func create(t *testing.T, p *board.Project, title string) string {
	t.Helper()
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: title, Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	return task.ID
}

func note(t *testing.T, p *board.Project, id string) {
	t.Helper()
	if err := p.NoteTask(board.Actor{Name: "human"}, id, "one more fact"); err != nil {
		t.Fatal(err)
	}
}

func TestTasksSinceANoteHoldsThatTaskAlone(t *testing.T) {
	p, _, id := fixture(t)
	s := newTestServer(t, p)
	r := readList(t, s)

	note(t, p, id)

	b := r.poll(t, s)
	if b.Full || !slices.Equal(b.ids(t), []string{id}) || len(b.Gone) != 0 {
		t.Fatalf("answer = full %v, tasks %v, gone %v; want %s alone", b.Full, b.ids(t), b.Gone, id)
	}
	r.checkMatchesFull(t, s, "note")
	if b := r.poll(t, s); b.Full || len(b.Tasks) != 0 {
		t.Errorf("with nothing changed: full %v, tasks %v; want none", b.Full, b.ids(t))
	}
}

func TestTasksSinceAToolUseHoldsItsTaskAlone(t *testing.T) {
	p, _, id := fixture(t)
	developer := board.Actor{Name: "developer", Session: "sess-since"}
	if err := p.RecordHook(developer, id, harness.HookSessionStart, harness.HookData{SessionID: "sess-since"}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)
	r := readList(t, s)

	if err := p.RecordToolUse(developer, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}

	b := r.poll(t, s)
	if b.Full || !slices.Equal(b.ids(t), []string{id}) {
		t.Fatalf("answer = full %v, tasks %v; want %s alone", b.Full, b.ids(t), id)
	}
	r.checkMatchesFull(t, s, "tool use")
}

func TestTasksSinceHoldsATaskThatAnotherTaskChanged(t *testing.T) {
	p, _, _ := fixture(t)
	blocker, blocked, base := create(t, p, "blocker"), create(t, p, "blocked"), create(t, p, "base")
	human := board.Actor{Name: "human"}
	s := newTestServer(t, p)
	r := readList(t, s)

	steps := []struct {
		name string
		edit board.Edit
		want []string
	}{
		{"add a blocker", board.Edit{ID: blocked, AddBlockedBy: []string{blocker}}, []string{blocker, blocked}},
		{"remove it", board.Edit{ID: blocked, RemoveBlockedBy: []string{blocker}}, []string{blocker, blocked}},
		{"list it in after", board.Edit{ID: blocked, AddAfter: []string{base}}, []string{base, blocked}},
		{"stack on it", board.Edit{ID: blocked, SetStackedOn: true, StackedOn: blocker}, []string{blocker, blocked}},
		{"rename the base", board.Edit{ID: blocker, SetTitle: true, Title: "renamed"}, []string{blocker}},
	}
	for _, step := range steps {
		if _, err := p.EditTask(human, step.edit); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		b := r.poll(t, s)
		want := slices.Clone(step.want)
		slices.Sort(want)
		if b.Full || !slices.Equal(b.ids(t), want) {
			t.Errorf("%s: full %v, tasks %v; want %v", step.name, b.Full, b.ids(t), want)
		}
		r.checkMatchesFull(t, s, step.name)
	}
}

func TestTasksSinceHoldsATaskThatTurnedStale(t *testing.T) {
	p, _, _ := fixture(t)
	now := p.Log.Now()
	clock := &now
	p.Log.Now = func() time.Time { return *clock }
	id := create(t, p, "silent soon")
	if _, err := p.MoveTask(board.Actor{Name: "human"}, board.Move{ID: id, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)
	r := readList(t, s)

	*clock = clock.Add(24 * time.Hour)

	b := r.poll(t, s)
	if b.Full || !slices.Contains(b.ids(t), id) {
		t.Fatalf("answer = full %v, tasks %v; want %s among them", b.Full, b.ids(t), id)
	}
	r.checkMatchesFull(t, s, "stale")
}

func TestTasksSinceAnotherReadersAnswerStillHoldsTheChange(t *testing.T) {
	p, _, id := fixture(t)
	developer := board.Actor{Name: "developer", Session: "sess-two"}
	if err := p.RecordHook(developer, id, harness.HookSessionStart, harness.HookData{SessionID: "sess-two"}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)
	first := readList(t, s)
	if err := p.RecordToolUse(developer, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}
	second := readList(t, s)
	second.poll(t, s)

	if b := first.poll(t, s); !slices.Contains(b.ids(t), id) {
		t.Errorf("tasks = %v; want %s, which changed after the first reader's list", b.ids(t), id)
	}
}

func TestTasksSinceNamesAChangedTaskThatTheFilterLeavesOut(t *testing.T) {
	p, _, _ := fixture(t)
	id := create(t, p, "leaves the filter")
	s := newTestServer(t, p)
	_, rec := changes(t, s, "status=new&since=0")
	since := rec.Header().Get("X-Acs-Sequence")

	if _, err := p.MoveTask(board.Actor{Name: "human"}, board.Move{ID: id, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	b, _ := changes(t, s, "status=new&since="+since)
	if b.Full || len(b.Tasks) != 0 || !slices.Equal(b.Gone, []string{id}) {
		t.Errorf("answer = full %v, tasks %v, gone %v; want %s gone", b.Full, b.ids(t), b.Gone, id)
	}
}

func TestTasksSinceFromBeforeARestartGetsTheFullList(t *testing.T) {
	p, _, _ := fixture(t)
	r := readList(t, newTestServer(t, p))
	restarted := newTestServer(t, p)

	b, _ := changes(t, restarted, "since="+r.since)

	if !b.Full || len(b.Tasks) != len(r.views) {
		t.Errorf("full = %v with %d tasks; want the full list of %d", b.Full, len(b.Tasks), len(r.views))
	}
}

func TestTasksSinceOfAnotherEpochGetsTheFullList(t *testing.T) {
	p, _, _ := fixture(t)
	old := readList(t, newTestServer(t, p))
	restarted := newTestServer(t, p)
	readList(t, restarted)

	b := old.poll(t, restarted)

	if !b.Full {
		t.Errorf("answer to the epoch %q of another server is not marked full", old.epoch)
	}
}

func TestTasksSinceAProfileReloadGetsTheFullList(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)
	r := readList(t, s)
	files := p.SourceFiles()
	path := files[len(files)-1]
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rewriteProfile(t, path, string(data)+"\n")

	b, _ := changes(t, s, "since="+r.since)

	if !b.Full {
		t.Error("answer after a profile reload is not marked full")
	}
}

func TestTasksSinceThatTheServerCannotServeGetsTheFullList(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)
	r := readList(t, s)
	last, err := strconv.Atoi(r.since)
	if err != nil {
		t.Fatal(err)
	}
	for _, since := range []string{"0", "-3", "tomorrow", "", strconv.Itoa(last - 1), strconv.Itoa(last + 1)} {
		b, _ := changes(t, s, "since="+since)
		if !b.Full || len(b.Tasks) != len(r.views) || b.Gone == nil {
			t.Errorf("since=%q: full %v with %d tasks, gone %v; want the full list of %d", since, b.Full, len(b.Tasks), b.Gone, len(r.views))
		}
	}
}

// The prompt files change and change back between the reads, so only the view
// that the reader got tells that its copy is old.
func TestTasksSinceCorrectsAViewThatDifferedFromTheStoredFacts(t *testing.T) {
	p, _, _ := fixture(t)
	id := create(t, p, "prompted")
	if _, err := p.MoveTask(board.Actor{Name: "human"}, board.Move{ID: id, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	composed, err := p.ComposePrompt("developer", "in-progress", nil)
	if err != nil {
		t.Fatal(err)
	}
	spawned(t, p, id, board.PromptHash(composed.Text))
	s := newTestServer(t, p)
	r := readList(t, s)
	r.poll(t, s)
	if got := compact(t, r.views[id]); !strings.Contains(got, `"prompt":"current"`) {
		t.Fatalf("the prompt of the session is not current: %s", got)
	}
	prose := filepath.Join(filepath.Dir(p.SourceFiles()[len(p.SourceFiles())-1]), "agents", "developer.md")

	rewriteProfile(t, prose, "other prose\n")
	note(t, p, id)
	r.poll(t, s)
	rewriteProfile(t, prose, "developer prose\n")
	r.poll(t, s)

	r.checkMatchesFull(t, s, "prose changed back")
}

func spawned(t *testing.T, p *board.Project, id, promptHash string) {
	t.Helper()
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeSessionSpawned, id, board.SessionSpawned{
			Agent: "developer", Name: "n", Backend: "terminal", Ref: "terminal:x", PromptHash: promptHash,
		})
		e.Actor = "coordinator"
		return []eventlog.Event{e}, err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Two first reads can record their answers in the other order than they read
// the log. The older one must not begin the comparison again.
func TestChangeLogKeepsItsEpochWhenAnOlderAnswerIsRecordedLate(t *testing.T) {
	p, _, id := fixture(t)
	older, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	note(t, p, id)
	newer, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	other := newer.Order[len(newer.Order)-1]
	var c changeLog

	first, _, _ := c.observe(p, newer, map[string]string{other: "before"}, nil)
	second, _, _ := c.observe(p, older, map[string]string{other: "after"}, nil)
	_, changed, ok := c.observe(p, newer, map[string]string{other: "after"}, &sinceQuery{since: newer.LastSeq()})

	if first != second {
		t.Errorf("the older answer began a new epoch")
	}
	if !ok || !slices.Contains(changed, other) {
		t.Errorf("served %v, changed %v; want %s, which changed after the first answer", ok, changed, other)
	}
}

// This test does not run in parallel: the count of asks is process-wide.
func TestAListRequestAsksForNoRawEvent(t *testing.T) {
	p, _, id := fixture(t)
	s := newTestServer(t, p)
	r := readList(t, s)
	note(t, p, id)

	before := board.EventAsks()
	getOK(t, s, "/api/tasks")
	r.poll(t, s)
	if got := board.EventAsks() - before; got != 0 {
		t.Errorf("a full list and a list since a sequence asked for raw events %d times, want 0", got)
	}
}
