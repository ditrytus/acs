// chip_sessions.js: a chip's own one-line-per-session layout (ACS-125),
// kept apart from app.js because it touches no DOM — [chipSessionLines] is
// what a task's sessions (in the order its own sessions view lists them)
// decide together, so it can run, and be tested, without a browser (see
// ../chip_sessions_test.mjs, run through node by TestChipSessionLines in
// chip_sessions_test.go).

// sessionIsLive mirrors the engine's own board.sessionIsLive: a session
// could still be running unless its own state is "ended" or "closed".
export function sessionIsLive(state) {
  return state !== "ended" && state !== "closed";
}

// chipSessionLines maps sessions to one line per session, in the same
// order: agent and state to show on it, and showFocus, true only once the
// session both can be focused (can_focus, a recorded ref) and is still
// live — the jump-to-a-window control belongs at the end of such a line,
// and no other.
export function chipSessionLines(sessions) {
  return (sessions || []).map((s) => ({
    agent: s.agent,
    state: s.state,
    showFocus: Boolean(s.can_focus) && Boolean(s.ref) && sessionIsLive(s.state),
  }));
}
