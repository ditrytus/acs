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
const config = { workflows, taskTypes: [] };

// T-10 is after T-9 by number, and before it by name.
const tasks = [
  task(1, { priority: 5, since: "2026-01-03T00:00:00Z" }),
  task(2, { status: "done", category: "done", owner: undefined, since: "2026-01-04T00:00:00Z" }),
  task(9, { status: "in-development", category: "active", owner: "developer", labels: { initiative: "redesign" } }),
  task(10, { priority: 1, type: "bug" }),
  task(11, { priority: 5, status: "in-development", category: "active", owner: "developer" }),
];

const items = (group, order, { filters = {}, folded = [] } = {}) =>
  listItems(tasks, columnView(tasks, filters, config, now), { group, order, folded });
const lines = (...args) =>
  items(...args)
    .map((i) => (i.task ? `${i.hidden ? "-" : ""}${i.task.id}` : `${i.folded ? ">" : ""}${i.label} ${i.count}:`))
    .join(" ");

assert.deepEqual(GROUPS.map(([g]) => g), ["none", "stage", "status", "owner", "type", "workflow", "initiative"]);
assert.deepEqual(ORDERS.map(([, label]) => label), ["dependencies", "priority", "last change", "number"]);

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

// A header counts the shown tasks that need the human, folded or not, so the
// headers add up to what the view "Needs you" counts inside the same filters.
const asking = [task(1, { open_question: "Which port?" }), task(2, { open_items: [{ type: "assumption", count: 2 }] }), task(3), task(4, { type: "bug", open_items: [{ type: "assumption", count: 1 }] })];
const needs = (filters = {}, closed = []) =>
  listItems(asking, columnView(asking, filters, config, now), { group: "type", order: "number", folded: closed })
    .filter((i) => !i.task)
    .map((i) => `${i.label}=${i.needs}`)
    .join(" ");
assert.equal(needs(), "feature=2 bug=1");
assert.equal(needs({ type: ["feature"] }, ["type:feature"]), "feature=2");

// What the browser kept, and the default for what it did not.
const defaults = { group: "none", order: "priority", relationsAs: "tree", folded: [] };
assert.deepEqual(arrangementOf({}), defaults);
assert.deepEqual(arrangementOf(null), defaults);
assert.deepEqual(arrangementOf({ group: "size", order: "deps", relationsAs: "graph", folded: "status:new" }), defaults);
const kept = { group: "status", order: "changed", relationsAs: "marks", folded: ["status:new"] };
assert.deepEqual(arrangementOf(kept), kept);

// The order by dependencies. A line is each row, indented by its depth, with
// "-" for a hidden one and its two chips in brackets.
function related(list, { relationsAs = "marks", group = "none", filters = {}, folded = [] } = {}) {
  const view = columnView(list, filters, config, now);
  return listItems(list, view, { group, order: "dependencies", relationsAs, folded })
    .map((i) => {
      if (!i.task) return `${i.label}:`;
      const chips = [i.waitsFor, i.waiting].filter(Boolean).join(", ");
      return `${".".repeat(i.depth ?? 0)}${i.hidden ? "-" : ""}${i.task.id}${chips ? ` [${chips}]` : ""}`;
    })
    .join(" | ");
}
const waiting = (n, blockers, more) => task(n, { blocked_by: blockers.map((b) => `T-${b}`), ...more });

// A task comes after what it waits for, however low its priority. Among tasks
// that do not wait for each other, priority and then number decide.
const chain = [waiting(1, [3], { priority: 1 }), task(2, { priority: 2 }), task(3, { priority: 5 }), task(4, { priority: 9 })];
assert.equal(related(chain), "T-2 | T-3 [1 waits for it] | T-1 [waits for 3] | T-4");
assert.equal(related(chain, { relationsAs: "tree" }), "T-2 | T-3 | .T-1 | T-4");

// The tree indents one step for each level, and keeps a task with its blocker.
const levels = [task(1), waiting(2, [1]), waiting(3, [2]), task(4)];
assert.equal(related(levels, { relationsAs: "tree" }), "T-1 | .T-2 | ..T-3 | T-4");
assert.equal(related(levels), "T-1 [1 waits for it] | T-2 [waits for 1, 1 waits for it] | T-3 [waits for 2] | T-4");

// A task that waits for two sits under the last of them, so that it is below
// both; its chip names the other. The marks name the first of them.
const two = [task(1), task(2), waiting(3, [1, 2]), waiting(4, [1])];
assert.equal(related(two, { relationsAs: "tree" }), "T-1 | .T-4 | T-2 | .T-3 [waits for 1]");
assert.equal(related(two), "T-1 [2 wait for it] | T-2 [1 waits for it] | T-3 [waits for 1 +1] | T-4 [waits for 1]");

// A done or dropped task is no blocker and waits for nothing.
const over = [task(1, { category: "done" }), waiting(2, [1]), task(3), waiting(4, [3], { category: "done" }), waiting(5, [99])];
for (const relationsAs of ["tree", "marks"]) assert.equal(related(over, { relationsAs }), "T-1 | T-2 | T-3 | T-4 | T-5", relationsAs);

// A task that the filters leave out is no parent: its child sits at its level.
// The chip still names it.
const middle = [task(1), waiting(2, [1], { type: "bug" }), waiting(3, [2])];
const noBugs = { filters: { type: { not: ["bug"] } } };
assert.equal(related(middle, { ...noBugs, relationsAs: "tree" }), "T-1 | .-T-2 | .T-3 [waits for 2]");
const noRoot = { ...noBugs, relationsAs: "tree" };
assert.equal(related([task(1, { type: "bug" }), waiting(2, [1])], noRoot), "-T-1 | T-2 [waits for 1]");

// A cycle is listed in number order, after what it waits for and before what
// waits for it.
const cycle = [waiting(10, [9]), waiting(9, [10, 1]), task(1, { priority: 5 }), waiting(2, [10], { priority: 1 })];
assert.equal(related(cycle, { relationsAs: "tree" }), "T-1 | .T-9 [waits for 10] | .T-10 [waits for 9] | ..T-2");
assert.deepEqual(related(cycle).match(/T-\d+/g), ["T-1", "T-9", "T-10", "T-2"]);

// A task that waits for one task of a cycle is a level below the whole cycle.
// Its chip names that task, unless it is the row just above.
const after = (blocker) => [waiting(1, [2]), waiting(2, [1]), waiting(3, [blocker])];
assert.equal(related(after(1), { relationsAs: "tree" }), "T-1 [waits for 2] | T-2 [waits for 1] | .T-3 [waits for 1]");
assert.equal(related(after(2), { relationsAs: "tree" }), "T-1 [waits for 2] | T-2 [waits for 1] | .T-3");

// A blocker in another group hands on its own blockers, as a hidden one does.
const through = [task(1, { priority: 2 }), waiting(2, [1], { type: "bug" }), waiting(3, [2], { priority: 1 })];
assert.equal(related(through, { relationsAs: "tree", group: "type" }), "feature: | T-1 | .T-3 [waits for 2] | bug: | T-2 [waits for 1]");

// Inside a group, only a task of the group is a parent.
const split = [task(1), waiting(2, [1], { type: "bug" })];
assert.equal(related(split, { relationsAs: "tree", group: "type" }), "bug: | T-2 [waits for 1] | feature: | T-1");

// A folded group is arranged as an open one.
assert.equal(related(levels, { relationsAs: "tree", group: "type", folded: ["type:feature"] }), "feature: | -T-1 | .-T-2 | ..-T-3 | -T-4");

// The other orders have no relations.
assert.deepEqual(items("none", "number").map((i) => Object.keys(i).sort().join())[0], "hidden,task");

