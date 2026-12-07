// next_row_test.mjs checks [rowView] and [sessionLine] (next/row.js): which
// session a row shows, what its mark claims, and what the row and the line of
// one session say. See TestNextRow, which shells out to it.
import assert from "node:assert/strict";
import { nextRun } from "./next/cron.js";
import { formatAge, rowView, sessionLine } from "./next/row.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const ago = (seconds) => new Date(now - seconds * 1000).toISOString();
const session = (agent, state, seconds, more) => ({ agent, state, state_since: ago(seconds), ...more });
const task = (sessions, more) => ({ id: "T-1", owner: "developer", category: "active", sessions, ...more });
const shown = (sessions, more) => {
  const s = rowView(task(sessions, more), now).session;
  return s && `${s.agent} ${s.kind} ${s.before}${s.age}${s.after}`;
};

// The session of the status's owner, and no other: a live session of another
// agent type is not the row's.
assert.equal(shown([session("reviewer", "started", 1), session("developer", "stopped", 600)]), "developer idle turn ended 10m ago");
assert.equal(shown([session("reviewer", "started", 30), session("deployer", "started", 5)]), null);
assert.equal(shown([session("developer", "started", 700), session("developer", "started", 20)]), "developer working 20s ago");

// A session that has closed or ended is no session of the row.
assert.equal(shown([session("developer", "closed", 1), session("developer", "ended", 1)]), null);
assert.equal(shown(undefined), null);

// A turn reads as working only while its last sign is younger than 90 s; the
// sign is the youngest of the state, the start and the last tool use.
assert.equal(shown([session("developer", "started", 89)]), "developer working 1m ago");
assert.equal(shown([session("developer", "started", 90)]), "developer unknown no sign for 1m");
assert.equal(shown([session("developer", "started", 600, { last_activity: ago(7) })]), "developer working 7s ago");
assert.equal(shown([session("developer", "started", 600, { started: ago(7200) })]), "developer unknown no sign for 10m");

assert.equal(shown([session("developer", "waiting", 3700)]), "developer waiting waits for you · 1h");
assert.equal(shown([session("developer", "spawned", 200000)]), "developer spawned starting · 2d");
assert.equal(shown([session("developer", "started", 4, { process_gone: true })]), "developer gone process gone · 4s");

// A human owner reads as "you", and the note is its first line that is not
// empty, without its markdown marks.
assert.equal(rowView(task([], { owner: "human" }), now).owner, "you");
assert.equal(rowView(task([], { owner: "system" }), now).owner, "system");
assert.equal(rowView(task([], { owner: "coordinator" }), now).owner, "coordinator");
assert.equal(rowView(task([], { owner: undefined }), now).owner, "");
assert.equal(rowView(task([], { type: "feature" }), now).type, "feature");
assert.equal(rowView(task([], { owner: "human" }), now).pill, "human");
assert.equal(rowView(task([], { category: "done", owner: undefined }), now).pill, "done");
assert.equal(rowView(task([], { last_note: "\n## **Done**: `make`\nmore" }), now).note, "Done: make");
assert.equal(rowView(task([]), now).note, "");

// A character that is no markdown mark stays: a mark at the start of a line
// takes a space after it, emphasis comes in pairs around words, and code is as
// written.
const note = (markdown) => rowView(task([], { last_note: markdown }), now).note;
for (const kept of ["-5 retries", "#123 fixed", "2*3 is 6", "a * b * c", "run *.go and *.js", "2**8 and 3**4", "one ` backtick"]) {
  assert.equal(note(kept), kept);
}
assert.equal(note("- first item"), "first item");
assert.equal(note("> - quoted item"), "quoted item");
assert.equal(note("* *new*, **bold** and ***both***."), "new, bold and both.");
assert.equal(note("set `a*b*` and **`x` now**"), "set a*b* and x now");
assert.equal(note("---\n```sh\nmake check\n```"), "make check");
assert.equal(note("##\n\nafter an empty heading"), "after an empty heading");

// A session that runs a tool names it, with the time it has run, and reads as
// working however long that is.
const running = (state, more) => session("developer", state, 600, { in_tool: "Bash", in_tool_since: ago(300), ...more });
const tool = (sessions) => rowView(task(sessions), now).session.tool;
assert.equal(shown([running("started")]), "developer working 5m");
assert.equal(tool([running("started")]), "Bash");
assert.equal(shown([running("started", { process_gone: true })]), "developer gone process gone · 5m");
assert.equal(tool([running("started", { process_gone: true })]), "");
assert.equal(tool([session("developer", "started", 5)]), "");
// An open question takes the place of the last note.
assert.equal(rowView(task([], { open_question: "\n**Which** port?\n1. 80", last_note: "noted" }), now).note, "Which port?");

// From 100 days an age is in weeks, and from 100 weeks in years of 365 days,
// so that up to 99 years it takes at most three characters.
const day = 86400e3;
assert.equal(formatAge(99 * day), "99d");
assert.equal(formatAge(100 * day), "14w");
assert.equal(formatAge(99 * 7 * day), "99w");
assert.equal(formatAge(100 * 7 * day), "1y");

// A line of one session: one that is over says its state and how long ago it
// got it.
for (const state of ["closed", "ended"]) {
  assert.deepEqual(sessionLine(session("developer", state, 7200), now), { agent: "developer", kind: state, tool: "", before: `${state} · `, after: " ago", age: "2h" });
}

// While the board does not answer, a session claims nothing: whatever it did
// last, and also when it is over, it is not known.
for (const s of [session("developer", "started", 4, { in_tool: "Bash", in_tool_since: ago(4) }), session("developer", "waiting", 4), session("developer", "started", 4, { process_gone: true }), session("developer", "closed", 4)]) {
  assert.deepEqual(sessionLine(s, now, true), { agent: "developer", kind: "unknown", tool: "", before: "not known · last ", after: "", age: "4s" });
}
assert.equal(rowView({ owner: "developer", sessions: [session("developer", "waiting", 4)] }, now, true).session.kind, "unknown");

// A session whose turn ended says what it left behind. The age counts from the
// end of the turn, and the tooltip lists each piece of work.
const left = (work, more) => session("developer", "stopped", 300, { background: { known: true, work }, last_activity: ago(500), ...more });
const lineOf = (s) => {
  const { kind, tool, more = "", before, after, age, title = "" } = sessionLine(s, now);
  return [kind, tool ? `${tool}${more} · ${age}` : `${before}${age}${after}`, title];
};
const command = { kind: "command", id: "c", text: "make check" };
const monitor = { kind: "monitor", id: "m", text: "tail log" };
const agent = { kind: "subagent", id: "a" };
const other = { kind: "other", id: "o" };
assert.deepEqual(lineOf(left([command])), ["quiet", "waits for a command · 5m", "command: make check"]);
assert.deepEqual(lineOf(left([monitor])), ["quiet", "watches · 5m", "monitor: tail log"]);
assert.deepEqual(lineOf(left([agent])), ["working", "a subagent works · 5m", "subagent"]);
assert.deepEqual(lineOf(left([other])), ["quiet", "background work runs · 5m", "other"]);
assert.deepEqual(lineOf(left([agent, monitor, command])), ["quiet", "waits for a command +2 · 5m", "command: make check\nmonitor: tail log\nsubagent"]);
assert.deepEqual(lineOf(left([])), ["idle", "idle · ended 5m ago", ""]);

// A subagent that uses a tool now is named with it, also when the report of the
// stop does not have it.
const using = { subagent: { in_tool: "Bash", in_tool_since: ago(12) } };
assert.deepEqual(lineOf(left([agent], using)), ["working", "subagent: Bash · 12s", "subagent"]);
assert.deepEqual(lineOf(left([agent, other], using)), ["working", "subagent: Bash +1 · 12s", "subagent\nother"]);
assert.deepEqual(lineOf(session("developer", "stopped", 300, using)), ["working", "subagent: Bash · 12s", "subagent"]);
assert.deepEqual(lineOf(left([command], using)).slice(0, 2), ["quiet", "waits for a command +1 · 5m"]);

// A scheduled prompt says when it comes next, from the end of the turn, and
// only the age of the turn for a rule that the page cannot read. Rules are in
// local time.
const rule = (time) => `${time.getMinutes()} ${time.getHours()} ${time.getDate()} ${time.getMonth() + 1} *`;
const scheduled = (...schedules) => left(schedules.map((schedule) => ({ kind: "scheduled", text: "look", schedule })));
const inMinutes = (minutes) => rule(new Date(now + minutes * 60e3));
assert.deepEqual(lineOf(scheduled(inMinutes(12))), ["idle", "wakes itself · next in 12m", "scheduled: look"]);
assert.deepEqual(lineOf(scheduled(inMinutes(40), inMinutes(7))).slice(0, 2), ["idle", "wakes itself +1 · next in 7m"]);
// A time that has passed says nothing of the next one: the line has the age of
// the turn. Another prompt that is still to come is named.
assert.equal(lineOf(scheduled(inMinutes(-1)))[1], "wakes itself · 5m");
assert.equal(lineOf(scheduled(inMinutes(-1), inMinutes(7)))[1], "wakes itself +1 · next in 7m");
for (const unread of [undefined, "", "every hour", "61 * * * *", "0 0 31 2 *"]) {
  assert.equal(lineOf(scheduled(unread))[1], "wakes itself · 5m", String(unread));
}

// A report that the harness did not give, or from before a later turn, tells
// nothing.
for (const background of [undefined, { known: false }, { known: true, before_turn: true, work: [command] }]) {
  assert.deepEqual(lineOf(session("developer", "stopped", 300, { background })), ["idle", "turn ended 5m ago", ""]);
}

// A turn that background work started reads as any turn, and its tooltip says
// what started it.
const own = { turn_origin: "background", background: { known: true, before_turn: true, work: [command] } };
assert.deepEqual(lineOf(session("developer", "started", 5, own)), ["working", "5s ago", "started by its own background work"]);
assert.deepEqual(lineOf(session("developer", "started", 5, { turn_origin: "human" })), ["working", "5s ago", ""]);
assert.deepEqual(lineOf(session("developer", "waiting", 5, own)), ["waiting", "waits for you · 5s", ""]);

// The rules of a scheduled prompt: ranges, lists, steps and the day of the week.
const from = new Date(2026, 0, 1, 12, 2).getTime();
const next = (schedule) => nextRun(schedule, from);
assert.equal(next("*/15 * * * *"), new Date(2026, 0, 1, 12, 15).getTime());
assert.equal(next("0,30 9-17 * * *"), new Date(2026, 0, 1, 12, 30).getTime());
assert.equal(next("0 9 * * 1-5"), new Date(2026, 0, 2, 9, 0).getTime());
assert.equal(next("0 9 * * 7"), new Date(2026, 0, 4, 9, 0).getTime());
assert.equal(next("0 9 10 * 1"), new Date(2026, 0, 5, 9, 0).getTime());
assert.equal(next("2 12 1 1 *"), new Date(2027, 0, 1, 12, 2).getTime());
assert.equal(next("0 0 29 2 *"), new Date(2028, 1, 29).getTime());

// The words of the work can be cut where the line has no room; what follows
// them, with the count and the age, stays.
for (const [s, words] of [[left([command, monitor]), "waits for a command"], [scheduled(inMinutes(12)), "wakes itself"], [left([agent], using), ""]]) {
  const line = sessionLine(s, now);
  assert.equal(line.words, words);
  assert.ok(line.before.startsWith(words));
}
