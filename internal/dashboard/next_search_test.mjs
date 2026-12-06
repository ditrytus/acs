// next_search_test.mjs checks the search of the new page (next/search.js):
// which tasks a phrase or a number finds, how many of them the filters leave
// out, and where the task with a number goes in the list. See TestNextSearch,
// which shells out to it.
import assert from "node:assert/strict";
import { columnView } from "./next/filters.js";
import { listItems } from "./next/groups.js";
import { search } from "./next/search.js";

const now = Date.parse("2026-01-10T12:00:00Z");
const task = (id, title, more) => ({
  id,
  title,
  status: "new",
  category: "todo",
  type: "feature",
  workflow: "delivery",
  owner: "coordinator",
  priority: 5,
  ...more,
});
const tasks = [
  task("ACS-12", "Export the Report", { labels: { initiative: "Redesign", emoji: "🔍" } }),
  task("ACS-33", "Import the data", { priority: 1 }),
  task("ACS-336", "Name the export", { status: "in-development", category: "active" }),
  task("ACS-340", "Say what 33 means", { status: "in-development", category: "active", priority: 1 }),
];

const everything = new Set(tasks.map((t) => t.id));
const find = (query, shown = everything) => {
  const found = search(tasks, shown, query);
  return found && [[...found.shown].join(" "), found.outside, found.first];
};

// A query with no word is no search.
assert.equal(find(""), null);
assert.equal(find("  "), null);

// Every word is in the id, the title or a value of a label, in any case and in
// any order.
assert.deepEqual(find("export"), ["ACS-12 ACS-336", 0, undefined]);
assert.deepEqual(find("REPORT redesign"), ["ACS-12", 0, undefined]);
assert.deepEqual(find("acs-3 export"), ["ACS-336", 0, undefined]);
assert.deepEqual(find("export nowhere"), ["", 0, undefined]);
// Neither the status nor the name of a label is searched.
assert.deepEqual(find("development"), ["", 0, undefined]);
assert.deepEqual(find("initiative"), ["", 0, undefined]);

// The task with the number, or with the whole id, comes first.
assert.deepEqual(find("33"), ["ACS-33 ACS-336 ACS-340", 0, "ACS-33"]);
assert.deepEqual(find(" acs-33 "), ["ACS-33 ACS-336", 0, "ACS-33"]);

// What matches and is not shown is counted; the task with the number is first
// only when it shows.
const active = new Set(["ACS-336", "ACS-340"]);
assert.deepEqual(find("export", active), ["ACS-336", 1, undefined]);
assert.deepEqual(find("33", active), ["ACS-336 ACS-340", 1, undefined]);

// The task with the number is the first row, and its group is the first group.
const view = columnView(tasks, {}, { workflows: [], taskTypes: [] }, now);
const lines = (arrangement, first) =>
  listItems(tasks, view, arrangement, first).map((item) => (item.task ? item.task.id : `[${item.value}]`));
assert.deepEqual(lines({ group: "none", order: "priority", folded: [] }, "ACS-336"), ["ACS-336", "ACS-33", "ACS-340", "ACS-12"]);
assert.deepEqual(lines({ group: "stage", order: "priority", folded: [] }, "ACS-336"), [
  "[active]",
  "ACS-336",
  "ACS-340",
  "[todo]",
  "ACS-33",
  "ACS-12",
]);

// In the order by dependencies it is first too, above the task that it waits
// for, and it says that it waits.
const blocked = tasks.map((t) => (t.id === "ACS-336" ? { ...t, blocked_by: ["ACS-33"] } : t));
const byDependencies = { group: "none", order: "dependencies", relationsAs: "tree", folded: [] };
const ordered = listItems(blocked, columnView(blocked, {}, { workflows: [], taskTypes: [] }, now), byDependencies, "ACS-336");
assert.deepEqual(
  ordered.map((item) => [item.task.id, item.depth, item.waitsFor]),
  [
    ["ACS-336", 0, "waits for 33"],
    ["ACS-33", 0, null],
    ["ACS-340", 0, null],
    ["ACS-12", 0, null],
  ],
);
