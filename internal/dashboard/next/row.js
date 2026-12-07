// What a row says about its task. Nothing here touches the page.

import { nextRun } from "./cron.js";

// A session in a turn that runs no tool reads as working only while its last
// sign of life is younger than this.
const WORKING_WITHIN = 90e3;

// The states of a session that is over.
export const OVER = new Set(["closed", "ended"]);

// Each mark of a session: what its tooltip says, and the words around the age
// of its last sign of life. While a session runs a tool, the tool's name and its
// time take the place of those words and that age; the tooltip stays. A session
// whose turn ended and left work has words of its own, from [LEFT].
export const MARKS = {
  working: { title: "working now", after: " ago" },
  quiet: { title: "background work" },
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

// What a session can leave behind when its turn ends, by the kind of the work:
// the words of its line and its mark. The line says the first of this list that
// the session has.
const LEFT = [
  ["command", { words: "waits for a command", mark: "quiet" }],
  ["monitor", { words: "watches", mark: "quiet" }],
  ["subagent", { words: "a subagent works", mark: "working" }],
  ["other", { words: "background work runs", mark: "quiet" }],
  ["scheduled", { words: "wakes itself", mark: "idle" }],
];

const rank = ({ kind }) => {
  const at = LEFT.findIndex(([known]) => known === kind);
  return at < 0 ? LEFT.findIndex(([known]) => known === "other") : at;
};

// leftBy returns what a session whose turn ended left behind, in the order of
// [LEFT], and whether the harness told it. A report from before a turn that
// came after it tells nothing. A subagent that uses a tool now is there,
// whatever the report says.
function leftBy({ background, subagent }) {
  const told = Boolean(background?.known && !background.before_turn);
  const work = told ? [...(background.work || [])] : [];
  if (subagent?.in_tool && !work.some((w) => w.kind === "subagent")) work.push({ kind: "subagent" });
  return { told, work: work.sort((a, b) => rank(a) - rank(b)) };
}

// sessionKind returns the kind of a session that is not over, at the time now:
// "working", "unknown", "waiting", "gone", "spawned", "idle", or "background"
// for one whose turn ended with work that runs or is scheduled.
export function sessionKind(s, now) {
  if (s.process_gone) return "gone";
  if (s.state === "waiting") return "waiting";
  if (s.state === "started") return s.in_tool || now - lastSign(s) < WORKING_WITHIN ? "working" : "unknown";
  if (s.state === "spawned") return "spawned";
  return leftBy(s).work.length ? "background" : "idle";
}

const liveSessions = (task) => (task.sessions || []).filter((s) => !OVER.has(s.state));

// sessionKinds returns the kind of each session of task that is not over, at
// the time now, as [sessionKind] gives it.
export const sessionKinds = (task, now) => liveSessions(task).map((s) => sessionKind(s, now));

// The live session of the status's owner with the youngest sign of life. A
// live session of another agent type is not the row's.
function sessionOf(task, now, lost) {
  const [best] = liveSessions(task)
    .filter((s) => s.agent === task.owner)
    .sort((a, b) => lastSign(b) - lastSign(a));
  return best ? sessionLine(best, now, lost) : null;
}

// backgroundLine returns the line of a session whose turn ended and left work.
// The age counts from the end of the turn. The tooltip lists each piece of
// work.
function backgroundLine(session, now) {
  const { work } = leftBy(session);
  const [first] = work;
  const { words, mark } = LEFT[rank(first)][1];
  const more = work.length > 1 ? ` +${work.length - 1}` : "";
  const title = work.map(({ kind, text }) => (text ? `${kind}: ${text}` : kind)).join("\n");
  const line = { agent: session.agent, kind: mark, tool: "", before: `${words}${more} · `, after: "", title, words };
  const ended = Date.parse(session.state_since);
  const age = formatAge(now - ended);
  const { in_tool: tool, in_tool_since: since } = session.subagent || {};
  if (first.kind === "subagent" && tool) {
    return { ...line, tool: `subagent: ${tool}`, more, before: "", words: "", age: formatAge(now - Date.parse(since)) };
  }
  if (first.kind !== "scheduled") return { ...line, age };
  line.label = words;
  const times = work.map((w) => nextRun(w.schedule, ended)).filter((time) => time > now);
  if (!times.length) return { ...line, age };
  return { ...line, before: `${words}${more} · next in `, age: formatAge(Math.min(...times) - now) };
}

// sessionLine returns what a line about session shows at the time now: its
// agent, the kind of its mark (a key of [MARKS]), and the tool or the words
// around its age. The kind of a session that is over is its state. A line can
// also have title, the tooltip of the line, label, the tooltip of the mark when
// that of its kind does not fit, more, which follows the tool, and words, the
// start of `before` that can be cut where the line has no room. lost says that the
// board does not answer: the page then claims nothing about a session.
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
  if (kind === "background") return backgroundLine(session, now);
  // GET /api/tasks gives in_tool only while the tool runs. A session whose
  // process is gone, or that waits, says that instead.
  const tool = (kind === "working" && session.in_tool) || "";
  const { before = "", after = "" } = tool ? {} : MARKS[kind];
  const since = tool ? Date.parse(session.in_tool_since) : lastSign(session);
  const line = { agent: session.agent, kind, tool, before, after, age: formatAge(now - since) };
  if (kind === "idle" && !leftBy(session).told) return { ...line, before: "turn ended ", label: "turn ended" };
  const own = session.state === "started" && session.turn_origin === "background" && (kind === "working" || kind === "unknown");
  return own ? { ...line, title: "started by its own background work" } : line;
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
// the board does not answer. The session cell shows session, the live session of
// the status's owner, and with none, owner, the name of the owner alone ("you"
// for the human). A task with no owner has neither.
export function rowView(task, now, lost) {
  return {
    note: firstLine(task.open_question || task.last_note),
    type: task.type || "",
    owner: task.owner === "human" ? "you" : task.owner || "",
    pill: task.owner === "human" && task.category !== "done" ? "human" : task.category,
    session: sessionOf(task, now, lost),
  };
}
