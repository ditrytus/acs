// next_row_test.mjs checks [rowView] (next/row.js): which session a row shows,
// what its mark claims and what the row says. See TestNextRow, which shells
// out to it.
import assert from "node:assert/strict";
import { rowView } from "./next/row.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const ago = (seconds) => new Date(now - seconds * 1000).toISOString();
const session = (agent, state, seconds, more) => ({ agent, state, state_since: ago(seconds), ...more });
const task = (sessions, more) => ({ id: "T-1", owner: "developer", category: "active", sessions, ...more });
const shown = (sessions, more) => {
  const s = rowView(task(sessions, more), now).session;
  return s && `${s.agent} ${s.kind} ${s.before}${s.age}${s.after}`;
};

// The session of the status's owner, else the one with the youngest sign.
assert.equal(shown([session("reviewer", "started", 1), session("developer", "stopped", 600)]), "developer idle idle · ended 10m ago");
assert.equal(shown([session("reviewer", "started", 30), session("deployer", "started", 5)]), "deployer working 5s ago");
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
assert.equal(rowView(task([], { owner: "human" }), now).pill, "human");
assert.equal(rowView(task([], { category: "done", owner: undefined }), now).pill, "done");
assert.equal(rowView(task([], { last_note: "\n## **Done**: `make`\nmore" }), now).note, "Done: make");
assert.equal(rowView(task([]), now).note, "");
