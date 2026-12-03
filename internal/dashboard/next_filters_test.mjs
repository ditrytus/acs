// next_filters_test.mjs checks the filters of the new page (next/filters.js):
// which tasks the stored filters keep, what each block lists and counts, and
// what a tick, "only" and "all" store. See TestNextFilters, which shells out to
// it.
import assert from "node:assert/strict";
import { all, columnView, isColumnKey, only, filtersOf, parseObject, toggle } from "./next/filters.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const task = (id, more) => ({ id, status: "new", category: "todo", type: "feature", workflow: "delivery", owner: "coordinator", ...more });
const session = (state, seconds, more) => ({ agent: "developer", state, state_since: new Date(now - seconds * 1000).toISOString(), ...more });

const workflows = [
  { name: "delivery", statuses: [{ name: "draft" }, { name: "new" }, { name: "in-development" }, { name: "done" }] },
];

const tasks = [
  task("T-1"),
  task("T-2", { labels: { initiative: "redesign" } }),
  task("T-3", { status: "in-development", category: "active", owner: "developer", blocked_by: ["T-1"], blocks: [], sessions: [session("started", 5), session("waiting", 5)] }),
  task("T-4", { status: "done", category: "done", owner: undefined, blocked_by: ["T-1"], sessions: [session("closed", 5)] }),
  task("T-5", { status: "draft", owner: "human", blocked_by: ["T-4"], sessions: [session("started", 600)] }),
];

const view = (filters) => columnView(tasks, filters, workflows, now);
const shown = (filters) => [...view(filters).shown].join(" ");
const block = (facet, filters = {}) => view(filters).blocks.find((b) => b.facet === facet);
const lines = (facet, filters) => block(facet, filters).values.map((v) => `${v.on ? "+" : "-"}${v.label} ${v.count}`);

// The blocks, their values, their order and their labels.
assert.deepEqual(view({}).blocks.map((b) => b.name), ["Needs you", "Stage", "Status", "Owner", "Sessions", "Waits for", "Initiative", "Type", "Workflow"]);
assert.deepEqual(lines("stage"), ["+active 1", "+to do 3", "+done 1"]);
// A status is where its workflow has it.
assert.deepEqual(lines("status"), ["+draft 1", "+new 2", "+in-development 1", "+done 1"]);
// The owner of a task that is done is nobody, the human is "you", and a block
// with no order of its own lists the largest count first and "—" last.
assert.deepEqual(lines("owner"), ["+coordinator 2", "+developer 1", "+you 1", "+— 1"]);
// A task counts once for each kind of its sessions that are not over.
assert.deepEqual(lines("session"), ["+working now 1", "+waits in its window 1", "+not known 1", "+no session 3"]);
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
assert.ok(columnView(later, { status: { not: ["new"] } }, workflows, now).shown.has("T-6"));
assert.ok(!columnView(later, { status: ["new"] }, workflows, now).shown.has("T-6"));

// A count is of the tasks that every other block keeps; the block's own filter
// does not count. A ticked or unticked value that the filter names stays listed
// with 0.
assert.deepEqual(lines("status", { status: ["new"] }), ["-draft 1", "+new 2", "-in-development 1", "-done 1"]);
assert.deepEqual(lines("stage", { status: ["new"] }), ["+to do 2"]);
assert.deepEqual(lines("status", { status: { not: ["new"] }, stage: ["active"] }), ["-new 0", "+in-development 1"]);
assert.equal(block("status").filtered, false);
assert.equal(block("status", { status: ["new"] }).filtered, true);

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
const needy = [task("T-1", { open_question: "Which?", open_assumptions: 1 }), task("T-2", { status: "proposed", owner: "human" }), task("T-3")];
const needs = columnView(needy, {}, workflows, now).blocks[0];
assert.deepEqual(needs.values.map((v) => `${v.label} ${v.count}`), ["question 1", "assumption 1", "proposal 1", "nothing 1"]);
assert.deepEqual([...columnView(needy, { needs: { not: ["nothing"] } }, workflows, now).shown], ["T-1", "T-2"]);
