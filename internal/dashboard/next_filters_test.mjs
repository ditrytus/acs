// next_filters_test.mjs checks the filters of the new page (next/filters.js):
// which tasks the stored filters keep, what each block lists and counts, and
// what a tick, "only" and "all" store. See TestNextFilters, which shells out to
// it.
import assert from "node:assert/strict";
import { all, columnView, keeps, isColumnKey, only, filtersOf, parseObject, toggle } from "./next/filters.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const task = (id, more) => ({ id, status: "new", category: "todo", type: "feature", workflow: "delivery", owner: "coordinator", ...more });
const session = (state, seconds, more) => ({ agent: "developer", state, state_since: new Date(now - seconds * 1000).toISOString(), ...more });

const status = (name, owner = "") => ({ name, owner });
const workflows = [
  { name: "delivery", statuses: [status("draft", "human"), status("new", "coordinator"), status("in-development", "developer"), status("done")] },
];
const config = { workflows, taskTypes: ["feature"] };

const tasks = [
  task("T-1"),
  task("T-2", { labels: { initiative: "redesign" } }),
  task("T-3", { status: "in-development", category: "active", owner: "developer", blocked_by: ["T-1"], blocks: [], sessions: [session("started", 5), session("waiting", 5)] }),
  task("T-4", { status: "done", category: "done", owner: undefined, blocked_by: ["T-1"], sessions: [session("closed", 5)] }),
  task("T-5", { status: "draft", owner: "human", blocked_by: ["T-4"], sessions: [session("started", 600)] }),
];

const view = (filters) => columnView(tasks, filters, config, now);
const shown = (filters) => [...view(filters).shown].join(" ");
const block = (facet, filters = {}) => view(filters).blocks.find((b) => b.facet === facet);
const lines = (facet, filters) => block(facet, filters).values.map((v) => `${v.on ? "+" : "-"}${v.label} ${v.count}`);

// The blocks, their values, their order and their labels.
const names = (v) => v.blocks.filter((b) => b.listed).map((b) => b.name);
assert.deepEqual(names(view({})), ["Needs you", "Stage", "Status", "Owner", "Sessions", "Waits for", "Initiative", "Type", "Workflow", "Priority"]);
assert.deepEqual(lines("stage"), ["+active 1", "+to do 3", "+frozen 0", "+done 1"]);
// The priorities of the tasks that are not done are in the order of the
// numbers, and "—" is always there.
const ranked = [
  task("T-1", { priority: 10 }),
  task("T-2", { priority: 2 }),
  task("T-3", { priority: 2, status: "done", category: "done" }),
  task("T-4", { priority: 7, status: "done", category: "done" }),
];
const priorities = (filters) =>
  columnView(ranked, filters, config, now).blocks.find((b) => b.facet === "priority").values.map((v) => `${v.on ? "+" : "-"}${v.label} ${v.count}`);
assert.deepEqual(priorities({}), ["+2 2", "+10 1", "+— 0"]);
// A priority that only a done task has is listed when the filter names it.
assert.deepEqual(priorities({ priority: { not: ["7"] } }), ["+2 2", "-7 1", "+10 1", "+— 0"]);
// A value of a stored filter that is not a number stands after the numbers.
assert.deepEqual(priorities({ priority: { not: ["high", "7"] } }), ["+2 2", "-7 1", "+10 1", "-high 0", "+— 0"]);
assert.deepEqual([...columnView(ranked, { priority: ["2"] }, config, now).shown], ["T-2", "T-3"]);
// A status is where its workflow has it.
assert.deepEqual(lines("status"), ["+draft 1", "+new 2", "+in-development 1", "+done 1"]);
// The owner of a task that is done is nobody, the human is "you", and a block
// with no order of its own lists the largest count first and "—" last.
assert.deepEqual(lines("owner"), ["+coordinator 2", "+developer 1", "+you 1", "+— 1"]);
// A task counts once for each kind of its sessions that are not over.
assert.deepEqual(lines("session"), ["+working now 1", "+background work 0", "+waits in its window 1", "+not known 1", "+starting 0", "+idle 0", "+process gone 0", "+no session 3"]);
// A task waits for a task that is not done; a task that is done waits for none.
assert.deepEqual(lines("blockers"), ["+nothing 4", "+other tasks 1"]);
assert.deepEqual(lines("initiative"), ["+redesign 1", "+— 4"]);

// The match of a task against filters stored as values to hide, and as values
// to keep.
assert.equal(shown({}), "T-1 T-2 T-3 T-4 T-5");
assert.equal(shown({ status: { not: ["new"] } }), "T-3 T-4 T-5");
assert.equal(shown({ status: ["new"] }), "T-1 T-2");
assert.equal(shown({ status: [] }), "");
assert.equal(shown({ status: ["new"], initiative: { not: ["—"] } }), "T-2");
// A task with several values shows while one of them is ticked.
assert.equal(shown({ session: ["working"] }), "T-3");
assert.equal(shown({ session: { not: ["working"] } }), "T-1 T-2 T-3 T-4 T-5");
assert.equal(shown({ session: { not: ["working", "waiting"] } }), "T-1 T-2 T-4 T-5");
// A filter of a block that the page does not have keeps every task.
assert.equal(shown({ colour: ["red"] }), "T-1 T-2 T-3 T-4 T-5");

// A value that appears later shows after values were only unticked, and stays
// hidden when some values are the ones to keep.
const later = [...tasks, task("T-6", { status: "review" })];
assert.ok(columnView(later, { status: { not: ["new"] } }, config, now).shown.has("T-6"));
assert.ok(!columnView(later, { status: ["new"] }, config, now).shown.has("T-6"));

// A count is of the tasks that every other block keeps; the block's own filter
// does not count. A ticked or unticked value that the filter names stays listed
// with 0.
assert.deepEqual(lines("status", { status: ["new"] }), ["-draft 1", "+new 2", "-in-development 1", "-done 1"]);
assert.deepEqual(lines("stage", { status: ["new"] }), ["+active 0", "+to do 2", "+frozen 0", "+done 0"]);
assert.deepEqual(lines("status", { status: { not: ["new"] }, stage: ["active"] }), ["+draft 0", "-new 0", "+in-development 1", "+done 0"]);
assert.equal(block("status").filtered, false);
assert.equal(block("status", { status: ["new"] }).filtered, true);

// Every value that the configuration defines is listed. A value with no task
// follows those with tasks, "—" last in each part; a block with an order keeps
// it.
const wide = {
  workflows: [
    ...workflows,
    { name: "operations", statuses: [status("new", "coordinator"), status("rollout", "deployer"), status("done")] },
  ],
  taskTypes: ["ops", "feature", "bug"],
};
const wideLines = (facet, list = tasks) => columnView(list, {}, wide, now).blocks.find((b) => b.facet === facet).values.map((v) => `${v.label} ${v.count}`);
assert.deepEqual(wideLines("status"), ["draft 1", "new 2", "rollout 0", "in-development 1", "done 1"]);
assert.deepEqual(wideLines("owner"), ["coordinator 2", "developer 1", "you 1", "— 1", "deployer 0"]);
assert.deepEqual(wideLines("type"), ["feature 5", "bug 0", "ops 0"]);
assert.deepEqual(wideLines("workflow"), ["delivery 5", "operations 0"]);

// A label of a task that is not done has a block, initiative first and the
// others by name, but not the emoji. Its values come from every task.
const labelled = [
  task("T-1", { labels: { team: "red", area: "ui", emoji: "🧪" } }),
  task("T-2", { status: "done", category: "done", labels: { team: "blue", old: "x", initiative: "redesign" } }),
];
const labelView = (filters) => columnView(labelled, filters, config, now);
const labelNames = (filters) => names(labelView(filters)).slice(6, -3);
assert.deepEqual(labelNames({}), ["area", "team"]);
// Initiative is there to group the list by, also when it is not listed.
assert.deepEqual(labelView({}).blocks.find((b) => b.facet === "initiative").values.map((v) => v.label), ["redesign", "—"]);
assert.deepEqual(labelView({}).blocks.find((b) => b.facet === "label:team").values.map((v) => `${v.label} ${v.count}`), ["blue 1", "red 1", "— 0"]);
// A label that no open task carries has a block while a filter names it.
assert.deepEqual(labelNames({ "label:old": ["x"], initiative: ["redesign"] }), ["Initiative", "area", "old", "team"]);
assert.deepEqual([...labelView({ "label:old": ["x"] }).shown], ["T-2"]);
assert.deepEqual(labelNames({ "label:emoji": ["🧪"] }), ["area", "team"]);
// A count of a saved view reads a label that no task carries as "—".
const labelValues = [...labelView({}).values.values()];
assert.deepEqual(labelValues.map((v) => keeps(v, { "label:team": ["blue"] })), [false, true]);
assert.deepEqual(labelValues.map((v) => keeps(v, { "label:gone": ["a"] })), [false, false]);
assert.deepEqual(labelValues.map((v) => keeps(v, { "label:gone": { not: ["a"] } })), [true, true]);
// A label with the name of a property of every object is a label as the others.
assert.deepEqual(
  columnView([task("T-1", { labels: { constructor: "a" } }), task("T-2")], {}, config, now).blocks.find((b) => b.facet === "label:constructor").values.map((v) => `${v.label} ${v.count}`),
  ["a 1", "— 1"],
);

// A tick, "only" and "all".
assert.deepEqual(toggle({}, "status", "new"), { status: { not: ["new"] } });
assert.deepEqual(toggle({ status: { not: ["new"] } }, "status", "done"), { status: { not: ["new", "done"] } });
assert.deepEqual(toggle({ status: { not: ["new"] } }, "status", "new"), {});
assert.deepEqual(only({}, "status", "new"), { status: ["new"] });
assert.deepEqual(toggle({ status: ["new"] }, "status", "done"), { status: ["new", "done"] });
assert.deepEqual(toggle({ status: ["new"] }, "status", "new"), { status: [] });
assert.deepEqual(all({ status: ["new"], type: ["bug"] }, "status"), { type: ["bug"] });

// What the storage holds can be anything.
assert.deepEqual(filtersOf({ status: { not: ["new"] }, type: ["bug"] }), { status: { not: ["new"] }, type: ["bug"] });
for (const broken of [undefined, null, 7, "x", [["new"]]]) assert.deepEqual(filtersOf(broken), {}, JSON.stringify(broken));
assert.deepEqual(filtersOf({ status: 7, type: { not: "x" }, owner: null }), {});
for (const broken of [null, "", "{", "null", "7", '"x"', "[1]"]) assert.deepEqual(parseObject(broken), {}, String(broken));

// The key of the column does nothing while the human types in a field.
const key = (tagName, more) => isColumnKey({ key: "[", target: { tagName }, ...more });
assert.equal(key("BODY"), true);
assert.equal(key("BUTTON"), true);
assert.equal(key("BODY", { repeat: true }), false);
assert.equal(key("BODY", { isComposing: true }), false);
for (const field of ["INPUT", "TEXTAREA", "SELECT"]) assert.equal(key(field), false, field);
assert.equal(isColumnKey({ key: "[", target: { tagName: "DIV", isContentEditable: true } }), false);
for (const modifier of ["metaKey", "ctrlKey", "altKey"]) assert.equal(key("BODY", { [modifier]: true }), false, modifier);
assert.equal(isColumnKey({ key: "]", target: { tagName: "BODY" } }), false);

// A task counts under each kind that it needs, and one with no need is
// "nothing". The block lists them in the order of the chips.
const needy = [task("T-1", { open_question: "Which?", open_items: [{ type: "assumption", count: 1 }] }), task("T-2", { status: "proposed", owner: "human" }), task("T-3")];
const needs = columnView(needy, {}, config, now).blocks[0];
assert.deepEqual(needs.values.map((v) => `${v.label} ${v.count}`), ["question 1", "assumption 1", "proposal 1", "review 0", "blocked 0", "permission 0", "failed move 0", "nothing 1"]);
assert.deepEqual([...columnView(needy, { needs: { not: ["nothing"] } }, config, now).shown], ["T-1", "T-2"]);
