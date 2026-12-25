package dashboard

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// human is the actor every write endpoint acts as: the dashboard already
// refused to start in an agent's shell, and D23 records every write it
// makes as the human's.
var human = board.Actor{Name: profile.ActorHuman}

// A moveRequest is the body of `POST /api/tasks/{id}/move`. Transition, when
// given, is the one transition that the move can use.
type moveRequest struct {
	To         string `json:"to"`
	Transition string `json:"transition"`
	Note       string `json:"note"`
	Force      bool   `json:"force"`
}

// handleMove serves `POST /api/tasks/{id}/move`.
func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in moveRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	wr := writeOf(r)
	if _, err := s.hub.project().MoveTask(human, board.Move{ID: id, To: in.To, Transition: in.Transition, Note: in.Note, Force: in.Force, Cut: wr.cut}); err != nil {
		writeError(w, http.StatusConflict, s.writes.refusal(wr, s.hub.project().CheckLimit(), err))
		return
	}
	s.afterWrite(true)
	s.respondTask(w, id)
}

// handleRunning serves `GET /api/tasks/{id}/running`: the check or the script
// that a write from the page runs on the task now. The body is an empty object
// when the server knows of none.
func (s *Server) handleRunning(w http.ResponseWriter, r *http.Request) {
	command, ok := s.writes.command(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusOK, struct{}{})
		return
	}
	writeJSON(w, http.StatusOK, command)
}

// A textRequest is the body of `POST /api/tasks/{id}/note`.
type textRequest struct {
	Text string `json:"text"`
}

// An answerRequest is the body of `POST /api/tasks/{id}/answer`. Question,
// when given, is [board.Task.AskSequence] of the question that Text answers.
type answerRequest struct {
	Text     string `json:"text"`
	Question int    `json:"question"`
}

// An answerRefusal is the body of a refusal that [board.ErrQuestionClosed]
// causes, so the page can tell it from every other refusal.
type answerRefusal struct {
	Error          string `json:"error"`
	QuestionClosed bool   `json:"question_closed"`
}

// handleAnswer serves `POST /api/tasks/{id}/answer`.
func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in answerRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.hub.project().AnswerTask(human, board.Answer{ID: id, Text: in.Text, Question: in.Question}); err != nil {
		if errors.Is(err, board.ErrQuestionClosed) {
			writeJSON(w, http.StatusConflict, answerRefusal{Error: err.Error(), QuestionClosed: true})
			return
		}
		writeError(w, http.StatusConflict, err)
		return
	}
	s.afterWrite(true)
	s.respondTask(w, id)
}

// A closeItemRequest is the body of `POST
// /api/tasks/{id}/items/{item}/close`.
type closeItemRequest struct {
	Outcome string `json:"outcome"`
	Note    string `json:"note"`
}

// handleCloseItem serves `POST /api/tasks/{id}/items/{item}/close`: the human
// chooses an outcome of an open item.
func (s *Server) handleCloseItem(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, err := strconv.Atoi(r.PathValue("item"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not the id of an item", r.PathValue("item")))
		return
	}
	var in closeItemRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.hub.project().CloseItem(human, "", id, item, in.Outcome, in.Note); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.afterWrite(false)
	s.respondTask(w, id)
}

// handleNote serves `POST /api/tasks/{id}/note`.
func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in textRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.hub.project().NoteTask(human, id, in.Text); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.afterWrite(false)
	s.respondTask(w, id)
}

// A priorityRequest is the body of `POST /api/tasks/{id}/priority`. A null
// or missing Priority clears the task's priority, the same as `acs edit
// --priority none`.
type priorityRequest struct {
	Priority *int `json:"priority"`
}

// handlePriority serves `POST /api/tasks/{id}/priority`.
func (s *Server) handlePriority(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in priorityRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := s.hub.project().EditTask(human, board.Edit{ID: id, SetPriority: true, Priority: in.Priority}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.afterWrite(true)
	s.respondTask(w, id)
}

// respondTask writes the full detail view of task id (the same shape `GET
// /api/tasks/{id}` gives) as the response of a successful write. It reads a
// fresh state directly from the project, not through the cache, so the
// human always sees the write they just made; [hub.loop] notices the same
// change for SSE subscribers within its own poll interval.
func (s *Server) respondTask(w http.ResponseWriter, id string) {
	st, err := s.hub.project().State()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := st.Task(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	d, err := s.taskDetail(st, t)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// afterWrite renders the board and, if checkpoint is true, checkpoints it,
// the same as every CLI command that changes a task does. A failure here is
// logged as a warning, not returned to the client: the task's own write
// already succeeded, and that is what the response reports.
func (s *Server) afterWrite(checkpoint bool) {
	if err := s.hub.project().Render(); err != nil {
		log.Printf("acs dashboard: warning: render: %v", err)
	}
	if !checkpoint {
		return
	}
	mode := s.hub.project().Config.CheckpointMode()
	if mode == board.CheckpointOff {
		return
	}
	p := s.hub.project()
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		log.Printf("acs dashboard: warning: checkpoint: %v", err)
		return
	}
	if mode == board.CheckpointPush {
		if err := p.StartPush(context.Background()); err != nil {
			log.Printf("acs dashboard: warning: push of the checkpoint: %v", err)
		}
	}
}
