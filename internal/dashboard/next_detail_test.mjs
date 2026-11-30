// next_detail_test.mjs checks what the detail of the new page keeps in the
// address and in the browser (next/detail-state.js), and what a line says about
// a session, one that is over too (next/row.js). See TestNextDetail, which
// shells out to it.
import assert from "node:assert/strict";
import { createMemory, readAddress, writeAddress } from "./next/detail-state.js";
import { sessionLine } from "./next/row.js";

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

// A browser that refuses its storage: the choices live as long as the page.
const refuse = () => {
  throw new Error("refused");
};
const refused = createMemory({ getItem: refuse, setItem: refuse });
refused.setWidth(420);
refused.setAgentsOpen("T-3", true);
assert.equal(refused.width(), 420);
assert.equal(refused.agentsOpen("T-3"), true);

// A session that is over says its state and how long ago it got it.
const now = Date.parse("2026-01-01T12:00:00Z");
const over = (state) => sessionLine({ agent: "developer", state, state_since: new Date(now - 7200e3).toISOString() }, now);
for (const state of ["closed", "ended"]) {
  assert.deepEqual(over(state), { agent: "developer", kind: state, tool: "", before: `${state} · `, after: " ago", age: "2h" });
}
