// next_detail_test.mjs checks what the detail of the new page keeps in the
// address and in the browser, and which facts of a task it lists
// (next/detail-state.js). See TestNextDetail, which shells out to it.
import assert from "node:assert/strict";
import { createMemory, factsOf, historyOf, readAddress, writeAddress } from "./next/detail-state.js";

// The address names the open task and its tab, in the form of the links that
// the server puts in a body.
assert.deepEqual(readAddress("#task=T-7&tab=task"), { task: "T-7", tab: "task" });
assert.deepEqual(readAddress("#task=T-7"), { task: "T-7", tab: "" });
assert.deepEqual(readAddress("#tab=task"), { task: "", tab: "" });
assert.deepEqual(readAddress(""), { task: "", tab: "" });
assert.equal(writeAddress({ task: "T-7", tab: "task" }), "#task=T-7&tab=task");
assert.equal(writeAddress({ task: "", tab: "task" }), "");

const items = new Map();
const storage = { getItem: (key) => items.get(key) ?? null, setItem: (key, value) => items.set(key, value) };
const memory = createMemory(storage);
assert.equal(memory.width(), 0);
memory.setWidth(500);
memory.setAgentsOpen("T-1", true);
memory.setAgentsOpen("T-2", true);
memory.setAgentsOpen("T-1", false);
// Another page of the same browser reads the same choices.
assert.equal(createMemory(storage).width(), 500);
assert.equal(createMemory(storage).agentsOpen("T-1"), false);
assert.equal(createMemory(storage).agentsOpen("T-2"), true);
memory.setWidth(0);
assert.equal(memory.width(), 0);
assert.equal(memory.allEvents(), false);
memory.setAllEvents(true);
assert.equal(createMemory(storage).allEvents(), true);

// The History tab shows the newest first, and the events of sessions, checks
// and actions only on request.
const events = ["task.created", "session.started", "check.ran", "action.ran", "task.labeled"].map((type) => ({ type }));
const types = (all) => historyOf(events, all).map((e) => e.type);
assert.deepEqual(types(false), ["task.labeled", "task.created"]);
assert.deepEqual(types(true), ["task.labeled", "action.ran", "check.ran", "session.started", "task.created"]);
assert.deepEqual(historyOf(undefined, true), []);

// A browser that refuses its storage: the choices live as long as the page.
const refuse = () => {
  throw new Error("refused");
};
const refused = createMemory({ getItem: refuse, setItem: refuse });
refused.setWidth(420);
refused.setAgentsOpen("T-3", true);
assert.equal(refused.width(), 420);
assert.equal(refused.agentsOpen("T-3"), true);

// The facts of a task, each with a key of its own, a label that has the name of
// a fact too. A fact with no value is not there.
const facts = factsOf({ type: "feature", priority: 2, labels: { priority: "high", emoji: "x" }, blocked_by: ["T-1"], waits_for: ["T-1", "T-2"], blocks: [] });
assert.deepEqual(facts, [
  { key: "type", name: "type", value: "feature" },
  { key: "priority", name: "priority", value: 2 },
  { key: "label:priority", name: "priority", value: "high" },
  { key: "waits for", name: "waits for", tasks: ["T-1", "T-2"] },
]);
