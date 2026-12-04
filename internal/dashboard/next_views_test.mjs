// next_views_test.mjs checks the saved views of the new page
// (next/views-state.js): the two first views, what the browser kept, the locked
// view, when a state differs from a view, the count of a view and the number
// keys. See TestNextViews, which shells out to it.
import assert from "node:assert/strict";
import { columnView } from "./next/filters.js";
import { createStore } from "./next/store.js";
import { countOf, moveStepOf, moved, sameState, viewKeyOf, viewsOf } from "./next/views-state.js";

const needs = { id: "needs", name: "Needs you", emoji: "🔔", locked: true, filters: { needs: { not: ["nothing"] } }, group: "none", order: "priority" };
const all = { id: "all", name: "All tasks", emoji: "📌", filters: {}, group: "none", order: "priority" };

// A browser with nothing kept has the two first views, and "All tasks" is open.
assert.deepEqual(viewsOf({}), { views: [needs, all], open: "all" });
assert.deepEqual(viewsOf({ views: "x", open: 1 }), { views: [needs, all], open: "all" });

const mine = { id: "v1", name: "Mine", emoji: "🚀", filters: { status: ["new"] }, group: "status", order: "number" };

// What was kept comes back, and "Needs you" is first and as it is made, whatever
// the browser holds for it.
assert.deepEqual(
  viewsOf({ views: [mine, { id: "needs", name: "Renamed", emoji: "🐛", filters: {}, group: "owner", order: "number" }], open: "v1" }),
  { views: [needs, mine], open: "v1" },
);
// A view that was removed stays removed. An open view that is gone leaves
// "Needs you" open.
assert.deepEqual(viewsOf({ views: [mine], open: "all" }), { views: [needs, mine], open: "needs" });
assert.deepEqual(viewsOf({ views: [], open: "needs" }), { views: [needs], open: "needs" });
// A view with no id or no name is left out, as is the second view of one id. A
// part that does not have its form takes its default.
assert.deepEqual(
  viewsOf({ views: [null, { name: "No id" }, { id: "v2" }, { id: "v3", name: "Bare", emoji: 7, filters: { status: 5 }, group: "x" }, { id: "v3", name: "Twice" }], open: "v3" }).views,
  [needs, { id: "v3", name: "Bare", emoji: "📌", filters: {}, group: "none", order: "priority" }],
);

// A state is the same when it keeps the same tasks in the same arrangement,
// whatever the order of its parts.
const state = { filters: { status: ["new", "done"], owner: { not: ["you", "—"] } }, group: "status", order: "number" };
assert.equal(sameState(state, { filters: { owner: { not: ["—", "you"] }, status: ["done", "new"] }, group: "status", order: "number" }), true);
assert.equal(sameState(state, { ...state, group: "none" }), false);
assert.equal(sameState(state, { ...state, order: "priority" }), false);
assert.equal(sameState(state, { ...state, filters: { status: ["new", "done"] } }), false);
// A list of values to keep is not the list of the same values to hide.
assert.equal(sameState({ ...state, filters: { status: ["new"] } }, { ...state, filters: { status: { not: ["new"] } } }), false);

// A storage that reads and refuses to write keeps what the page wrote.
const full = createStore({ getItem: () => JSON.stringify({ open: "all" }), setItem: () => { throw new Error("full"); } }, "k");
full.write({ open: "v1" });
assert.deepEqual(full.read(), { open: "v1" });

// The count of a view is that of the tasks its filters keep, whatever the
// filters of the column.
const now = Date.parse("2026-01-10T12:00:00Z");
const task = (n, more) => ({ id: `T-${n}`, status: "new", category: "todo", type: "feature", workflow: "delivery", owner: "coordinator", ...more });
const tasks = [task(1, { open_question: "Which port?" }), task(2, {}), task(3, { status: "done", category: "done" })];
const { values } = columnView(tasks, { status: ["done"] }, { workflows: [], taskTypes: [] }, now);
assert.equal(countOf(needs, values), 1);
assert.equal(countOf(all, values), 3);
assert.equal(countOf(mine, values), 2);

// The keys 1 to 9 name the first nine views, outside a field and with no
// modifier. A held key counts once.
const key = (k, more) => viewKeyOf({ key: k, target: { tagName: "BODY" }, ...more });
assert.equal(key("1"), 0);
assert.equal(key("9"), 8);
for (const k of ["0", "a", "[", "10"]) assert.equal(key(k), -1, k);
for (const more of [{ metaKey: true }, { ctrlKey: true }, { altKey: true }, { repeat: true }, { isComposing: true }]) {
  assert.equal(key("1", more), -1, JSON.stringify(more));
}
for (const tagName of ["INPUT", "TEXTAREA", "SELECT"]) assert.equal(key("1", { target: { tagName } }), -1, tagName);
assert.equal(key("1", { target: { tagName: "DIV", isContentEditable: true } }), -1);

// A view moves to the place that is asked for, never to that of "Needs you" and
// never past the end. "Needs you" and an unknown view do not move.
const [a, b, c] = ["a", "b", "c"].map((id) => ({ id, name: id }));
const ids = (views) => views.map((v) => v.id);
const list = [needs, a, b, c];
assert.deepEqual(ids(moved(list, "c", 1)), ["needs", "c", "a", "b"]);
assert.deepEqual(ids(moved(list, "a", 2)), ["needs", "b", "a", "c"]);
assert.deepEqual(ids(moved(list, "b", 0)), ["needs", "b", "a", "c"]);
assert.deepEqual(ids(moved(list, "a", 9)), ["needs", "b", "c", "a"]);
assert.deepEqual(ids(moved(list, "needs", 2)), ids(list));
assert.deepEqual(ids(moved(list, "gone", 1)), ids(list));

// Alt with an arrow up or down moves a view; no other key does.
const arrow = (more) => ({ key: "ArrowUp", altKey: true, ctrlKey: false, metaKey: false, shiftKey: false, ...more });
assert.equal(moveStepOf(arrow()), -1);
assert.equal(moveStepOf(arrow({ key: "ArrowDown" })), 1);
assert.equal(moveStepOf(arrow({ altKey: false })), 0);
assert.equal(moveStepOf(arrow({ metaKey: true })), 0);
assert.equal(moveStepOf(arrow({ ctrlKey: true })), 0);
assert.equal(moveStepOf(arrow({ shiftKey: true })), 0);
assert.equal(moveStepOf(arrow({ key: "ArrowLeft" })), 0);
