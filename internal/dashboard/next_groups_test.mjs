// next_groups_test.mjs checks how the new page arranges its list
// (next/groups.js): the three orders, the groups of each property with their
// places and counts, and what the browser kept. See TestNextGroups, which
// shells out to it.
import assert from "node:assert/strict";
import { columnView } from "./next/filters.js";
import { arrangementOf, GROUPS, listItems, ORDERS } from "./next/groups.js";

const now = Date.parse("2026-01-10T12:00:00Z");
const task = (n, more) => ({
  id: `T-${n}`,
  status: "new",
  category: "todo",
  type: "feature",
  workflow: "delivery",
  owner: "coordinator",
  since: "2026-01-01T00:00:00Z",
  ...more,
});
const workflows = [{ name: "delivery", statuses: [{ name: "new" }, { name: "in-development" }, { name: "done" }] }];

// T-10 is after T-9 by number, and before it by name.
const tasks = [
  task(1, { priority: 5, since: "2026-01-03T00:00:00Z" }),
  task(2, { status: "done", category: "done", owner: undefined, since: "2026-01-04T00:00:00Z" }),
  task(9, { status: "in-development", category: "active", owner: "developer", labels: { initiative: "redesign" } }),
  task(10, { priority: 1, type: "bug" }),
  task(11, { priority: 5, status: "in-development", category: "active", owner: "developer" }),
];

const items = (group, order, { filters = {}, folded = [] } = {}) =>
  listItems(tasks, columnView(tasks, filters, workflows, now), { group, order, folded });
const lines = (...args) =>
  items(...args)
    .map((i) => (i.task ? `${i.hidden ? "-" : ""}${i.task.id}` : `${i.folded ? ">" : ""}${i.label} ${i.count}:`))
    .join(" ");

assert.deepEqual(GROUPS.map(([g]) => g), ["none", "stage", "status", "owner", "type", "workflow", "initiative"]);
assert.deepEqual(ORDERS.map(([, label]) => label), ["priority", "last change", "number"]);

// The lowest priority first and a task with none last; the newest change first;
// the highest number first. Equal rows are in the order of their numbers.
assert.equal(lines("none", "priority"), "T-10 T-1 T-11 T-2 T-9");
assert.equal(lines("none", "changed"), "T-2 T-1 T-9 T-10 T-11");
assert.equal(lines("none", "number"), "T-11 T-10 T-9 T-2 T-1");

// A group takes the place and the label of its value in the filter block.
assert.equal(lines("stage", "priority"), "active 2: T-11 T-9 to do 2: T-10 T-1 done 1: T-2");
assert.equal(lines("status", "number"), "new 2: T-10 T-1 in-development 2: T-11 T-9 done 1: T-2");
assert.equal(lines("owner", "number"), "coordinator 2: T-10 T-1 developer 2: T-11 T-9 — 1: T-2");
assert.equal(lines("type", "number"), "feature 4: T-11 T-9 T-2 T-1 bug 1: T-10");
assert.equal(lines("workflow", "number"), "delivery 5: T-11 T-10 T-9 T-2 T-1");
// The task with no value is in the last group, however large it is.
assert.equal(lines("initiative", "number"), "redesign 1: T-9 — 4: T-11 T-10 T-2 T-1");

// A group counts its shown tasks, so the counts add up to the list's; a group
// with none has no header.
const filtered = { filters: { status: { not: ["done"] } } };
assert.equal(lines("stage", "number", filtered), "active 2: T-11 T-9 to do 2: T-10 T-1 -T-2");
for (const [group] of GROUPS.slice(1)) {
  const headers = items(group, "number", filtered).filter((i) => !i.task);
  assert.equal(headers.reduce((sum, h) => sum + h.count, 0), 4, group);
}

// A task that the filters leave out keeps its place in a group that shows.
assert.equal(lines("status", "number", { filters: { type: ["bug"] } }), "new 1: T-10 -T-1 -T-11 -T-9 -T-2");

// A folded group keeps its header and its count. A fold belongs to its property.
const folded = { folded: ["status:new"] };
assert.equal(lines("status", "number", folded), ">new 2: -T-10 -T-1 in-development 2: T-11 T-9 done 1: T-2");
assert.equal(lines("stage", "number", folded), "active 2: T-11 T-9 to do 2: T-10 T-1 done 1: T-2");

// What the browser kept, and the default for what it did not.
const defaults = { group: "none", order: "priority", folded: [] };
assert.deepEqual(arrangementOf({}), defaults);
assert.deepEqual(arrangementOf(null), defaults);
assert.deepEqual(arrangementOf({ group: "size", order: "deps", folded: "status:new" }), defaults);
const kept = { group: "status", order: "changed", folded: ["status:new"] };
assert.deepEqual(arrangementOf(kept), kept);
