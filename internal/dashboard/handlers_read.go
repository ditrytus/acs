package dashboard

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// handleProject serves `GET /api/project`.
func (s *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.projectView(st))
}

// handleWorkflows serves `GET /api/workflows`. The workflows come from the
// profile alone, not from st, but reading it first keeps the same
// not-found-log error path as every other endpoint.
func (s *Server) handleWorkflows(w http.ResponseWriter, r *http.Request) {
	if _, err := s.state(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, workflowsView(s.proj))
}

// handleTaskList serves `GET /api/tasks`: the list view of every task that
// matches the query's filters. A filter is a query parameter whose key is
// one of [board.WhereKeys]; its value matches the same way `acs list
// --status VALUE` does (equality, a comma between values is OR). This is
// narrower than the CLI's own `--where`, which also has `!=` and `~`; a
// client that needs those reads `GET /api/tasks` unfiltered and narrows the
// result itself.
func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request) {
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	filters, err := queryWhereFilters(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	items := make([]taskListItem, 0, len(st.Order))
	for _, id := range st.Order {
		t := st.Tasks[id]
		v := s.proj.TaskView(st, t, nil)
		v.Body, v.History = "", nil
		ok, err := board.MatchesAllWhere(filters, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if !ok {
			continue
		}
		items = append(items, taskListItem{
			TaskView:        v,
			ReturnTo:        t.ReturnTo,
			OpenAssumptions: len(t.OpenAssumptions()),
			OpenQuestion:    openQuestion(t),
		})
	}
	writeJSON(w, http.StatusOK, items)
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
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := st.Task(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, s.proj.TaskView(st, t, &board.Actor{Name: profile.ActorHuman}))
}

// handleEvents serves `GET /api/events?after=&task=&actor=&type=&limit=`:
// events after sequence number after (default 0), matching every given
// exact filter, oldest first, cut to limit entries (default: no cut) — the
// same order and shape [handleStream] streams, so a client can back-fill
// with this endpoint and then follow the stream from where it left off.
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
	limit, err := queryInt(q, "limit", 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	task, actor, typ := q.Get("task"), q.Get("actor"), q.Get("type")

	out := make([]eventView, 0)
	for _, v := range eventViews(st, 0) {
		switch {
		case v.Sequence <= after:
			continue
		case task != "" && v.Task != task:
			continue
		case actor != "" && v.Actor != actor:
			continue
		case typ != "" && v.Type != typ:
			continue
		}
		out = append(out, v)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, out)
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
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.proj.NeedsYouView(st))
}

// handleIndex serves `GET /`: the embedded placeholder page.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}

// handleStream serves `GET /api/stream`: one server-sent event per new log
// event, plus a comment line every [keepAliveInterval] to keep the
// connection open.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, cancel := s.hub.subscribe()
	defer cancel()

	keepAlive := time.NewTicker(keepAliveInterval)
	defer keepAlive.Stop()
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
		case <-keepAlive.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
