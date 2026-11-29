// load_gate_test.mjs checks [createLoadGate] and [drawnSequence]
// (static/load_gate.js): the page runs one load at a time, and says no more
// than every answer of a load covers. See TestLoadGate, which shells out to
// it.
import assert from "node:assert/strict";
import { createLoadGate, drawnSequence } from "./static/load_gate.js";

const settle = () => new Promise((resolve) => setImmediate(resolve));

const loads = [];
const gate = createLoadGate(() => new Promise((resolve, reject) => loads.push({ resolve, reject })));

// Calls during a load share one more, which starts when that load ends.
const first = gate();
const second = gate();
const third = gate();
assert.equal(loads.length, 1);
assert.equal(second, third);

let secondDone = false;
second.then(() => (secondDone = true));
loads[0].resolve();
await first;
await settle();
assert.equal(loads.length, 2);
assert.equal(secondDone, false);

// A call during that one more load asks for another.
const fourth = gate();
assert.equal(loads.length, 2);
loads[1].resolve();
await second;
await settle();
assert.equal(loads.length, 3);

// A load that fails does not stop the next.
const fifth = gate();
loads[2].reject(new Error("no answer"));
await assert.rejects(fourth, /no answer/);
await settle();
assert.equal(loads.length, 4);
loads[3].resolve();
await fifth;

// With no load running, a call starts one at once.
await settle();
gate();
assert.equal(loads.length, 5);

// The answers of one load can come from different states of the log.
assert.equal(drawnSequence([7, 5, 6]), 5);
