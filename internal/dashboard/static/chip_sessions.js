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

// formatAge writes ms as a short age: "12s" below a minute, then whole
// minutes, "5m", then "1h5m". It mirrors the engine's own board.FormatAge.
export function formatAge(ms) {
  const secs = Math.max(0, Math.floor(ms / 1000));
  if (secs < 60) return `${secs}s`;
  const mins = Math.floor(secs / 60);
  if (mins < 60) return `${mins}m`;
  return mins % 60 === 0 ? `${mins / 60}h` : `${Math.floor(mins / 60)}h${mins % 60}m`;
}

// ageText is the age that a running session's line adds after its state:
// "12s ago", counted from the time of its last activity, at nowMs.
export function ageText(sinceISO, nowMs) {
  return `${formatAge(nowMs - new Date(sinceISO).getTime())} ago`;
}

// silentText is what a stale task's session line adds: "silent 25m",
// counted from the time of the task's last event, at nowMs.
export function silentText(sinceISO, nowMs) {
  return `silent ${formatAge(nowMs - new Date(sinceISO).getTime())}`;
}

// chipSessionLines maps sessions to one line per session, in the same
// order: agent and state to show on it, and showFocus, true only once the
// session both can be focused (can_focus, a recorded ref) and is still
// live — the jump-to-a-window control belongs at the end of such a line,
// and no other.
//
// A running session that has a last_activity also carries activity, that
// time, for the age after its state. stale is the task's own stale value
// (empty for a task that is not) and owner the agent type that owns its
// status: the owner's last line carries silentSince, the time the task's
// last event, for the "silent" mark. A stale task whose owner has no
// session gets a line of its own, in state "none".
export function chipSessionLines(sessions, stale, owner) {
  const lines = (sessions || []).map((s) => ({
    agent: s.agent,
    state: s.state,
    showFocus: Boolean(s.can_focus) && Boolean(s.ref) && sessionIsLive(s.state),
    ...(s.state === "started" && s.last_activity ? { activity: s.last_activity } : {}),
  }));
  if (stale && owner) {
    let i = lines.length - 1;
    while (i >= 0 && lines[i].agent !== owner) i--;
    if (i < 0) {
      lines.push({ agent: owner, state: "none", showFocus: false });
      i = lines.length - 1;
    }
    lines[i].silentSince = stale.since;
  }
  return lines;
}
