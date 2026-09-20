package dashboard

import "net/http"

// A focusRequest is the body of `POST /api/sessions/focus`.
type focusRequest struct {
	Task  string `json:"task"`
	Agent string `json:"agent"`
}

// handleFocus serves `POST /api/sessions/focus`: the dashboard's "jump to a
// window" button (D23, ACS-75). It runs the task's own live session of
// Agent's backend's own focus operation ([board.Project.Focus]) and changes
// nothing on the board — no render, no checkpoint, the same reason
// [board.Project.Focus] itself records no event.
func (s *Server) handleFocus(w http.ResponseWriter, r *http.Request) {
	var in focusRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := st.Task(in.Task)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err := s.focus(r.Context(), t, in.Agent); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
