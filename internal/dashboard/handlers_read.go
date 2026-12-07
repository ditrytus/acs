package dashboard

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// handleProject serves `GET /api/project`.
func (s *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	st, err := s.readState(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v, err := s.projectView(st)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleWorkflows serves `GET /api/workflows`: the workflows of the
// profile, each with its own live counts from the current state (ACS-112).
func (s *Server) handleWorkflows(w http.ResponseWriter, r *http.Request) {
	st, err := s.readState(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v, err := workflowsView(s.hub.project(), st)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleTaskList serves `GET /api/tasks`: the list view of every task that
// matches the query's filters. A filter is a query parameter whose key is
// one of [board.WhereKeys]; its value matches the same way `acs list
// --status VALUE` does (equality, a comma between values is OR). This is
// narrower than the CLI's own `--where`, which also has `!=` and `~`; a
// client that needs those reads `GET /api/tasks` unfiltered and narrows the
// result itself.
//
// With `since`, the answer is a [taskChanges] instead: the tasks that changed
// since that answer, or the whole list when [changeLog] cannot tell.
func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request) {
	answer, status, err := s.taskListAnswer(w, r)
	if err != nil {
		writeError(w, status, err)
		return
	}
	writeJSON(w, status, answer)
}

// taskListAnswer returns the body and the status of [Server.handleTaskList],
// and sets the headers of the answer. It composes one answer at a time, as
// [changeLog] requires.
func (s *Server) taskListAnswer(w http.ResponseWriter, r *http.Request) (any, int, error) {
	s.changes.mu.Lock()
	defer s.changes.mu.Unlock()
	st, err := s.readState(w)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	filters, err := queryWhereFilters(r.URL.Query())
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	p := s.hub.project()
	q := querySince(r.URL.Query())
	seq, err := lastSequence(st)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if s.changes.serves(p, seq, q) {
		facts, err := s.changes.reader.Read(p, st)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		epoch, changed, ok, err := s.changes.observe(p, st, facts, q)
		if err != nil {
			return nil, http.StatusInternalServerError, err
		}
		if ok {
			answer := taskChanges{Tasks: []taskListItem{}, Gone: []string{}}
			sent := make(map[string]string, len(changed))
			for _, id := range changed {
				item, shown, err := s.newTaskListItem(p, st, st.Tasks[id], filters)
				if err != nil {
					return nil, http.StatusBadRequest, err
				}
				sent[id] = item.OutsideFacts()
				if shown {
					answer.Tasks = append(answer.Tasks, item)
				} else {
					answer.Gone = append(answer.Gone, id)
				}
			}
			s.changes.record(sent)
			w.Header().Set(epochHeader, epoch)
			return answer, http.StatusOK, nil
		}
	}
	items := make([]taskListItem, 0, len(st.Order))
	facts := make(map[string]string, len(st.Order))
	for _, id := range st.Order {
		item, shown, err := s.newTaskListItem(p, st, st.Tasks[id], filters)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
		facts[id] = item.OutsideFacts()
		if shown {
			items = append(items, item)
		}
	}
	epoch, _, _, err := s.changes.observe(p, st, facts, nil)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	w.Header().Set(epochHeader, epoch)
	if q != nil {
		return taskChanges{Full: true, Tasks: items, Gone: []string{}}, http.StatusOK, nil
	}
	return items, http.StatusOK, nil
}

// newTaskListItem returns the list entry of t, and whether it matches filters.
// The moves are those of p's profile.
func (s *Server) newTaskListItem(p *board.Project, st *board.State, t *board.Task, filters []board.WhereFilter) (taskListItem, bool, error) {
	v, err := s.taskListView(st, t)
	if err != nil {
		return taskListItem{}, false, err
	}
	v.Body = ""
	shown, err := board.MatchesAllWhere(filters, v)
	if err != nil {
		return taskListItem{}, false, err
	}
	question, err := t.AskSequence()
	if err != nil {
		return taskListItem{}, false, err
	}
	openQ, err := openQuestion(t)
	if err != nil {
		return taskListItem{}, false, err
	}
	return taskListItem{
		TaskView:         v,
		ReturnTo:         t.ReturnTo,
		OpenAssumptions:  len(t.OpenAssumptions()),
		OpenQuestion:     openQ,
		QuestionSequence: question,
		Column:           taskColumn(v.Status, t.ReturnTo),
		OpenableLinks:    openableLinks(t.Links),
		OpenableWorkdir:  s.openableWorkdir(t),
		Moves:            humanMoves(p.Profile.Workflows[t.Workflow], t.Status),
		ShortcutsListed:  listsShortcuts(p.Profile.Workflows[t.Workflow], t.Status),
	}, shown, err
}

// queryWhereFilters builds the `acs list --where`-style filters that
// [handleTaskList] applies, one per [board.WhereKeys] key present in q; see
// [handleTaskList] for the equality-only, comma-is-OR semantics this gives.
func queryWhereFilters(q url.Values) ([]board.WhereFilter, error) {
	var filters []board.WhereFilter
	for _, key := range board.WhereKeys {
		value := q.Get(key)
		if value == "" {
			continue
		}
		f, err := board.ParseWhere(key + "=" + value)
		if err != nil {
			return nil, err
		}
		filters = append(filters, f)
	}
	return filters, nil
}

// handleTaskDetail serves `GET /api/tasks/{id}`: the full view of `acs show
// -o json`, with the transitions a human can do now, since the dashboard is
// always the human's own view.
func (s *Server) handleTaskDetail(w http.ResponseWriter, r *http.Request) {
	st, err := s.readState(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := st.Task(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	d, err := s.taskDetail(st, t)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// handleEvents serves `GET
// /api/events?after=&before=&task=&actor=&type=&q=&limit=`: events between
// after (exclusive, default 0) and before (exclusive, default: unbounded),
// oldest first. task, actor and type each take one or more comma-separated
// exact values, an OR — the same convention `GET /api/tasks`'s own query
// filters use ([queryWhereFilters]) — and q matches a case-insensitive
// substring of the event's own summary. limit cuts the result: with no before, it keeps
// the first limit (the same order and shape [handleStream] streams, so a
// client can back-fill with this endpoint and then follow the stream from
// where it left off); with before, it keeps the last limit instead, so a
// client gets the events immediately before those it already has, not the
// project's very first ones.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	q := r.URL.Query()
	after, err := queryInt(q, "after", 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	before, err := queryInt(q, "before", 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	limit, err := queryInt(q, "limit", 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tasks, actors, types := splitCSV(q.Get("task")), splitCSV(q.Get("actor")), splitCSV(q.Get("type"))
	search := strings.ToLower(q.Get("q"))

	out := make([]eventView, 0)
	views, err := eventViews(s.hub.project(), st, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for _, v := range views {
		switch {
		case v.Sequence <= after:
			continue
		case before > 0 && v.Sequence >= before:
			continue
		case len(tasks) > 0 && !slices.Contains(tasks, v.Task):
			continue
		case len(actors) > 0 && !slices.Contains(actors, v.Actor):
			continue
		case len(types) > 0 && !slices.Contains(types, v.Type):
			continue
		case search != "" && !strings.Contains(strings.ToLower(v.Summary), search):
			continue
		}
		out = append(out, v)
	}
	if limit > 0 && len(out) > limit {
		if before > 0 {
			out = out[len(out)-limit:]
		} else {
			out = out[:limit]
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// splitCSV splits s on commas, for a query parameter that takes one or more
// comma-separated values; "" returns nil (no filter), never [""].
func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// queryInt parses q's key as an integer, or returns def if it is absent.
func queryInt(q url.Values, key string, def int) (int, error) {
	raw := q.Get(key)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a number", key, raw)
	}
	return n, nil
}

// handleNeedsYou serves `GET /api/needs-you`: the structured shape of the
// board's own "Needs you" section.
func (s *Server) handleNeedsYou(w http.ResponseWriter, r *http.Request) {
	st, err := s.readState(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	v, err := s.hub.project().NeedsYouView(st)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.hub.markGoneWaiting(v.Waiting)
	writeJSON(w, http.StatusOK, newNeedsYouView(v, newLinker(s.hub.project(), st)))
}

// handleStream serves `GET /api/stream`: one server-sent event per new log
// event, plus the frame "alive" every [signOfLifeInterval]. The frame has a
// name and carries no data of the board. The name lets the page's EventSource
// give it to a listener.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	// A client takes the answer to mean that events reach it from now on, so
	// the server subscribes it before it answers.
	ch, cancel := s.hub.subscribe()
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	signOfLife := time.NewTicker(s.signOfLife)
	defer signOfLife.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case frame, open := <-ch:
			if !open {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-signOfLife.C:
			if _, err := w.Write([]byte("event: alive\ndata: {}\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// taskDetail returns the answer of a task endpoint for t.
func (s *Server) taskDetail(st *board.State, t *board.Task) (taskDetailView, error) {
	v, err := s.taskView(st, t, &board.Actor{Name: profile.ActorHuman})
	if err != nil {
		return taskDetailView{}, err
	}
	d, err := newTaskDetailView(v, t, newLinker(s.hub.project(), st))
	if err != nil {
		return taskDetailView{}, err
	}
	d.OpenableWorkdir = s.openableWorkdir(t)
	return d, nil
}
