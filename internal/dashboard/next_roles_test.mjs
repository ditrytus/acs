// next_roles_test.mjs checks the roles of the header (next/roles-state.js):
// their order, their marks, what hover says and how a long list folds. See
// TestNextRoles, which shells out to it.
import assert from "node:assert/strict";
import { foldRoles, rolesOf } from "./next/roles-state.js";

const now = Date.parse("2026-01-02T12:00:00Z");
const ago = (s) => new Date(now - s * 1000).toISOString();
const project = (names, sessions = []) => ({
  agents: [...names.map((name) => ({ name, scope: "project" })), { name: "developer", scope: "task" }],
  sessions,
});
const session = (agent, state, fields = {}) => ({ agent, state, name: `p-${agent}`, state_since: ago(600), started: ago(600), ...fields });
const shows = (roles) => roles.map((r) => [r.agent, r.kind]);

// The coordinator is first, and an agent type of a task is no role.
assert.deepEqual(shows(rolesOf(project(["architect", "coordinator"]), now, false)), [["coordinator", "none"], ["architect", "none"]]);
assert.deepEqual(rolesOf(null, now, false), []);

// A role takes the rule of a row, and a session that is over is no session.
const some = project(["coordinator", "a", "b", "c"], [
  session("coordinator", "started", { last_activity: ago(4) }),
  session("a", "started"),
  session("b", "stopped", { process_gone: true }),
  session("c", "closed"),
]);
assert.deepEqual(shows(rolesOf(some, now, false)), [["coordinator", "working"], ["a", "unknown"], ["b", "gone"], ["c", "none"]]);

// Hover says the name of the session, its state and its age.
assert.deepEqual(rolesOf(some, now, false).map((r) => r.title), [
  "p-coordinator\nworking now · 4s ago",
  "p-a\nno sign for 10m",
  "p-b\nprocess gone · 10m",
  "c\nno session",
]);
const tool = project(["coordinator"], [session("coordinator", "started", { in_tool: "Bash", in_tool_since: ago(120) })]);
assert.equal(rolesOf(tool, now, false)[0].title, "p-coordinator\nBash · 2m");

// While the board does not answer, the page claims nothing about a role.
assert.deepEqual(rolesOf(some, now, true).map((r) => r.kind), ["unknown", "unknown", "unknown", "unknown"]);
assert.equal(rolesOf(some, now, true)[3].title, "c\nnot known");

// Only a session that is not over and that has a window can be put in front.
const focus = project(["coordinator", "a", "b"], [
  session("coordinator", "stopped", { can_focus: true, ref: "w" }),
  session("a", "closed", { can_focus: true, ref: "w" }),
  session("b", "stopped", { can_focus: true }),
]);
assert.deepEqual(rolesOf(focus, now, false).map((r) => r.canFocus), [true, false, false]);

// Four roles all show; with more, the first four show and the item for the rest
// has the mark of the most urgent of them.
const roles = (...kinds) => kinds.map((kind, i) => ({ agent: `r${i}`, kind }));
let folded = foldRoles(roles("idle", "idle", "idle", "idle"));
assert.deepEqual([folded.shown.length, folded.hidden.length, folded.urgent], [4, 0, null]);
const urgent = (...kinds) => foldRoles(roles("waiting", "idle", "idle", "idle", ...kinds)).urgent;
const order = ["waiting", "gone", "unknown", "working", "quiet", "spawned", "idle", "none"];
order.forEach((kind, i) => assert.equal(urgent(...order.slice(i).reverse()), kind));
