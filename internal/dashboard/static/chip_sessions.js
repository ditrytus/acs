// chip_sessions.js: a chip's own one-line-per-session layout (ACS-125),
// kept apart from app.js because it touches no DOM — [chipSessionLines] is
// what a task's sessions (in the order its own sessions view lists them)
// decide together, so it can run, and be tested, without a browser (see
// ../chip_sessions_test.mjs, run through node by TestChipSessionLines in
// chip_sessions_test.go).

// sessionIsLive mirrors the engine's own board.SessionIsLive: a session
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

// toolAgeText is the age that follows the name of a running tool: "for 40s",
// counted from the start of the tool, at nowMs.
export function toolAgeText(sinceISO, nowMs) {
  return `for ${formatAge(nowMs - new Date(sinceISO).getTime())}`;
}

// silentText is what a stale task's session line adds: "silent 25m",
// counted from the time of the task's last event, at nowMs.
export function silentText(sinceISO, nowMs) {
  return `silent ${formatAge(nowMs - new Date(sinceISO).getTime())}`;
}

// chipSessionLines maps sessions to lines: one for each session that may
// still run, in the order given, then one for each agent type and state of
// the sessions that are over ("ended" or "closed"), in the order of the
// first session of each. Each line carries agent and state to show on it,
// indices, the places of its sessions in sessions, and showFocus, true only
// once the session both can be focused (can_focus, a recorded ref) and is
// still live — the jump-to-a-window control belongs at the end of such a
// line, and no other.
//
// A group of more than one session over is one line with count, the size of
// the group, and never showFocus: nothing in it is live. A group of one is
// a line like any other.
//
// A running session that has a last_activity also carries activity, that
// time, for the age after its state. One that runs a tool carries tool, the
// tool's name, and activity is then in_tool_since. A live session whose
// process is gone carries gone, and activity is then process_gone_since.
//
// stale is the task's own stale value (empty for a task that is not) and
// owner the agent type that owns its status: the line of the owner's last
// session carries silentSince, the time of the task's last event, for the
// "silent" mark. A stale task whose owner has no session gets a line of its
// own, in state "none", with no indices.
export function chipSessionLines(sessions, stale, owner) {
  const all = sessions || [];
  const lines = [];
  const lineOf = new Array(all.length);
  const groups = new Map();
  all.forEach((s, i) => {
    if (sessionIsLive(s.state)) {
      lineOf[i] = lines.length;
      const tool = !s.process_gone && s.state === "started" && s.in_tool;
      const running = tool ? s.in_tool_since : s.state === "started" && s.last_activity;
      const activity = s.process_gone ? s.process_gone_since : running;
      lines.push({
        agent: s.agent,
        state: s.state,
        showFocus: Boolean(s.can_focus) && Boolean(s.ref),
        indices: [i],
        ...(s.process_gone ? { gone: true } : {}),
        ...(activity ? { activity } : {}),
        ...(tool ? { tool } : {}),
      });
      return;
    }
    const key = `${s.agent}\u0000${s.state}`;
    if (!groups.has(key)) groups.set(key, { agent: s.agent, state: s.state, showFocus: false, indices: [] });
    groups.get(key).indices.push(i);
  });
  for (const group of groups.values()) {
    for (const i of group.indices) lineOf[i] = lines.length;
    if (group.indices.length > 1) group.count = group.indices.length;
    lines.push(group);
  }
  if (stale && owner) {
    let i = all.length - 1;
    while (i >= 0 && all[i].agent !== owner) i--;
    let line;
    if (i < 0) {
      line = { agent: owner, state: "none", showFocus: false, indices: [] };
      lines.push(line);
    } else {
      line = lines[lineOf[i]];
    }
    line.silentSince = stale.since;
  }
  return lines;
}
