package dashboard

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// e2eFixture builds one project with a fresh task for each of the seven
// human actions ACS-74's acceptance criteria name: accept, send a review
// back with a note, answer a question, acknowledge an assumption, change a
// priority, a refused move, and a forced move — set up through [board.Project]
// directly (the same way a coordinator or an agent would have moved each
// task there before the human ever opens the dashboard), so [TestActingEndToEnd]
// touches nothing but the HTTP API the page's own buttons call.
func e2eFixture(t *testing.T) (p *board.Project, ids map[string]string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(fixtureProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFixtureAgentProse(t, dir)
	// developer's in-progress is instance: reuse, and ACS-140 now runs
	// agent.spawn on every return from an interrupt; ACS_BACKEND=none keeps
	// that a trial, never a real window.
	t.Setenv("ACS_BACKEND", "none")
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "e2e", Prefix: "E", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err = board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	coordinator := board.Actor{Name: "coordinator"}
	developer := board.Actor{Name: "developer", Session: "sess-1"}

	toReview := func(title string) string {
		t.Helper()
		task, err := p.CreateTask(coordinator, board.NewTask{Title: title, Type: "feature"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.MoveTask(coordinator, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.MoveTask(developer, board.Move{ID: task.ID, To: "review"}); err != nil {
			t.Fatal(err)
		}
		return task.ID
	}

	ids = map[string]string{}

	// accept: already approved, so the dashboard's own move succeeds with
	// no force.
	ids["accept"] = toReview("ship the accept button")
	if err := p.ApproveTask(board.Actor{Name: "human"}, ids["accept"], ""); err != nil {
		t.Fatal(err)
	}

	// send-back: a plain review task; the human sends it back with a note.
	ids["sendBack"] = toReview("send this one back")

	// refused: review, not approved — accept refuses until forced.
	ids["refused"] = toReview("not approved yet")

	// forced: the same shape as refused, forced through separately so the
	// refused case is left refused for its own assertion.
	ids["forced"] = toReview("force this one through")

	// question: a decision interrupt, for /answer.
	questionTask, err := p.CreateTask(coordinator, board.NewTask{Title: "pick a library", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, board.Move{ID: questionTask.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.AskTask(developer, board.Ask{ID: questionTask.ID, Text: "library A or B?"}); err != nil {
		t.Fatal(err)
	}
	ids["question"] = questionTask.ID

	// assumption: an open assumption, for /ack.
	assumptionTask, err := p.CreateTask(coordinator, board.NewTask{Title: "assumed something", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(developer, assumptionTask.ID, "assuming the default config, since none was given"); err != nil {
		t.Fatal(err)
	}
	ids["assumption"] = assumptionTask.ID

	// priority: any task, for /priority.
	priorityTask, err := p.CreateTask(coordinator, board.NewTask{Title: "needs a priority", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	ids["priority"] = priorityTask.ID

	return p, ids
}

// lastActor returns the actor of the most recent event on task id, for
// asserting that a write the dashboard made is recorded as the human's.
func lastActor(t *testing.T, p *board.Project, id string) string {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(task.Events) == 0 {
		t.Fatalf("%s has no events", id)
	}
	return task.Events[len(task.Events)-1].Actor
}

// TestActingEndToEnd is ACS-74's acceptance criterion 2: an end-to-end
// proof, scripted through the same JSON API the page's own buttons call,
// of every action kind the brief lists — accept, send a review back with a
// note, answer a question, acknowledge an assumption, change a priority, a
// refused move, and a forced move — checking after each one that the
// fixture's own log shows it as the human's, whatever agent moved the task
// there before.
func TestActingEndToEnd(t *testing.T) {
	p, ids := e2eFixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })

	t.Run("accept", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["accept"]+"/move", `{"to":"done"}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		if !strings.Contains(body, `"status": "done"`) {
			t.Errorf("body = %s, want status done", body)
		}
		if actor := lastActor(t, p, ids["accept"]); actor != "human" {
			t.Errorf("last actor = %q, want human", actor)
		}
	})

	t.Run("send-back with a note", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["sendBack"]+"/move", `{"to":"in-progress","note":"needs more work on the edge cases"}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		if !strings.Contains(body, `"status": "in-progress"`) {
			t.Errorf("body = %s, want status in-progress", body)
		}
		if !strings.Contains(body, "needs more work on the edge cases") {
			t.Errorf("body = %s, want the note", body)
		}
		if actor := lastActor(t, p, ids["sendBack"]); actor != "human" {
			t.Errorf("last actor = %q, want human", actor)
		}
	})

	t.Run("answer a question", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["question"]+"/answer", `{"text":"library A, it has fewer dependencies"}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		if !strings.Contains(body, `"status": "in-progress"`) {
			t.Errorf("body = %s, want it back in in-progress", body)
		}
		if actor := lastActor(t, p, ids["question"]); actor != "human" {
			t.Errorf("last actor = %q, want human", actor)
		}
	})

	t.Run("acknowledge an assumption", func(t *testing.T) {
		_, before := get(t, s, "/api/tasks/"+ids["assumption"])
		if !strings.Contains(before, "assuming the default config") {
			t.Fatalf("fixture setup: expected an open assumption: %s", before)
		}
		status, body := post(t, s, "/api/tasks/"+ids["assumption"]+"/ack", `{}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		_, after := get(t, s, "/api/tasks")
		if strings.Contains(after, `"open_assumptions"`) {
			t.Errorf("after ack, no task should still report open_assumptions: %s", after)
		}
		if actor := lastActor(t, p, ids["assumption"]); actor != "human" {
			t.Errorf("last actor = %q, want human", actor)
		}
	})

	t.Run("change a priority", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["priority"]+"/priority", `{"priority":2}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		if !strings.Contains(body, `"priority": 2`) {
			t.Errorf("body = %s, want priority 2", body)
		}
		if actor := lastActor(t, p, ids["priority"]); actor != "human" {
			t.Errorf("last actor = %q, want human", actor)
		}
	})

	t.Run("a refused move", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["refused"]+"/move", `{"to":"done"}`)
		if status != http.StatusConflict {
			t.Fatalf("status = %d, want 409: %s", status, body)
		}
		if !strings.Contains(body, "approval") {
			t.Errorf("body = %s, want the engine's own approval refusal", body)
		}
		_, detail := get(t, s, "/api/tasks/"+ids["refused"])
		if !strings.Contains(detail, `"status": "review"`) {
			t.Errorf("a refused move must not have changed the status: %s", detail)
		}
	})

	t.Run("a forced move", func(t *testing.T) {
		status, body := post(t, s, "/api/tasks/"+ids["forced"]+"/move", `{"to":"done","force":true}`)
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		if !strings.Contains(body, `"status": "done"`) {
			t.Errorf("body = %s, want status done", body)
		}
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		task, err := s.Task(ids["forced"])
		if err != nil {
			t.Fatal(err)
		}
		last := task.Events[len(task.Events)-1]
		var d board.TaskMoved
		if err := last.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if !d.Forced {
			t.Error("the move's own event must record Forced")
		}
		if last.Actor != "human" {
			t.Errorf("actor = %q, want human", last.Actor)
		}
	})
}
