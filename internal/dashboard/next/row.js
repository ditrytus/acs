// What a row says about its task. Nothing here touches the page.

// A session in a turn that runs no tool reads as working only while its last
// sign of life is younger than this.
const WORKING_WITHIN = 90e3;

// The states of a session that is over.
export const OVER = new Set(["closed", "ended"]);

// Each mark of a session: what its tooltip says, and the words around the age
// of its last sign of life. While a session runs a tool, the tool's name and its
// time take the place of those words and that age; the tooltip stays.
export const MARKS = {
  working: { title: "working now", after: " ago" },
  unknown: { title: "not known", before: "no sign for " },
  waiting: { title: "waits in its window", before: "waits for you · " },
  gone: { title: "process gone", before: "process gone · " },
  spawned: { title: "starting", before: "starting · " },
  idle: { title: "idle", before: "idle · ended ", after: " ago" },
};

// formatAge writes ms in the largest whole unit: "12s", "5m", "2h", "3d". A
// long age changes its unit, weeks from 100 days and years of 365 days from 100
// weeks, so that up to 99 years it fits the fixed box of the row.
export function formatAge(ms) {
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;
  const days = Math.floor(s / 86400);
  if (days < 100) return `${days}d`;
  if (days < 100 * 7) return `${Math.floor(days / 7)}w`;
  return `${Math.floor(days / 365)}y`;
}

const lastSign = (s) =>
  Math.max(...[s.last_activity, s.in_tool_since, s.state_since, s.started].map((time) => Date.parse(time) || 0));

// sessionKind returns the kind of a session that is not over, at the time now:
// a key of [MARKS].
export function sessionKind(s, now) {
  if (s.process_gone) return "gone";
  if (s.state === "waiting") return "waiting";
  if (s.state === "started") return s.in_tool || now - lastSign(s) < WORKING_WITHIN ? "working" : "unknown";
  return s.state === "spawned" ? "spawned" : "idle";
}

const liveSessions = (task) => (task.sessions || []).filter((s) => !OVER.has(s.state));

// sessionKinds returns the kind of each session of task that is not over, at
// the time now: a key of [MARKS].
export const sessionKinds = (task, now) => liveSessions(task).map((s) => sessionKind(s, now));

// The session that matters most: one of the status's owner, else any, and of
// those the one with the youngest sign of life.
function sessionOf(task, now, lost) {
  const live = liveSessions(task);
  const owners = live.filter((s) => s.agent === task.owner);
  const [best] = (owners.length ? owners : live).sort((a, b) => lastSign(b) - lastSign(a));
  if (!best) return null;
  return sessionLine(best, now, lost);
}

// sessionLine returns what a line about session shows at the time now: its
// agent, its kind, and the tool or the words around its age. The kind of a
// session that is over is its state. lost says that the board does not answer:
// the page then claims nothing about a session.
export function sessionLine(session, now, lost) {
  if (lost) {
    const age = formatAge(now - lastSign(session));
    return { agent: session.agent, kind: "unknown", tool: "", before: "not known · last ", after: "", age };
  }
  if (OVER.has(session.state)) {
    const age = formatAge(now - Date.parse(session.state_since));
    return { agent: session.agent, kind: session.state, tool: "", before: `${session.state} · `, after: " ago", age };
  }
  const kind = sessionKind(session, now);
  // GET /api/tasks gives in_tool only while the tool runs. A session whose
  // process is gone, or that waits, says that instead.
  const tool = (kind === "working" && session.in_tool) || "";
  const { before = "", after = "" } = tool ? {} : MARKS[kind];
  const since = tool ? Date.parse(session.in_tool_since) : lastSign(session);
  return { agent: session.agent, kind, tool, before, after, age: formatAge(now - since) };
}

// A line that only draws: the fence of a code block, or a rule.
const DRAWN = /^\s*(```|~~~|([-*_]\s*){3,}$)/;
// The marks of a heading, a quote or a list at the start of a line. Each takes a
// space after it, so that "-5" and "#12" stay.
const LEADING = /^\s*((#{1,6}|>|[-*+])(\s+|$))+/;
const CODE = /`([^`]+)`/g;
// Asterisks in a pair around words. One beside a letter or a space is no mark.
const EMPHASIS = /(?<![\w*])(\*{1,3})(?![\s*])(.*?[^\s*])\1(?![\w*])/g;

// plain returns line without its marks. The text of code stays as written.
function plain(line) {
  const code = [];
  return line
    .replace(LEADING, "")
    .replace(CODE, (_, text) => `\0${code.push(text) - 1}\0`)
    .replace(EMPHASIS, "$2")
    .replace(/\0(\d+)\0/g, (_, i) => code[i])
    .trim();
}

// firstLine returns the first line of markdown that says something, without its
// marks.
const firstLine = (markdown) =>
  (markdown || "")
    .split("\n")
    .map((line) => (DRAWN.test(line) ? "" : plain(line)))
    .find(Boolean) || "";

// rowView returns what the row of task shows at the time now. lost says that
// the board does not answer.
export function rowView(task, now, lost) {
  return {
    note: firstLine(task.open_question || task.last_note),
    owner: task.owner === "human" ? "you" : task.owner || "",
    pill: task.owner === "human" && task.category !== "done" ? "human" : task.category,
    session: sessionOf(task, now, lost),
  };
}
