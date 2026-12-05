// next_asked_test.mjs checks [createAsked] (next/asked.js): when the new page
// reads what waits for the human, and which answer it gives for a task. See
// TestNextAsked, which shells out to it.
import assert from "node:assert/strict";
import { mock } from "node:test";
import { createAsked } from "./next/asked.js";

mock.timers.enable({ apis: ["setTimeout"] });
console.error = () => {};

const answer = { questions: [{ id: "A", sequence: 1 }], assumptions: [] };
const nothing = { questions: [], assumptions: [] };
const asks = (id) => ({ id, open_question: "Which port?" });

let reads = 0;
let fails = false;
let drawn = 0;
let again = 0;
const asked = createAsked({
  fetch: async () => {
    reads++;
    return fails ? new Response("no", { status: 500 }) : new Response(JSON.stringify(answer));
  },
  draw: () => drawn++,
  again: () => again++,
});

// A task that waits is read once for each new item of it. A task that does not
// wait is not read.
await asked.read({ id: "Q" });
assert.equal(reads, 0);
const first = asks("A");
await asked.read(first);
await asked.read(first);
assert.deepEqual([reads, drawn], [1, 1]);
assert.deepEqual(asked.of(first), answer);

// The answer is for one task only, and another task starts with nothing.
assert.deepEqual(asked.of(asks("B")), nothing);
fails = true;
const other = asks("B");
await asked.read(other);
assert.deepEqual(asked.of(other), nothing);

// A failed read asks again later, and then reads the same item once more.
mock.timers.tick(5000);
assert.equal(again, 1);
fails = false;
await asked.read(other);
assert.equal(reads, 3);
assert.deepEqual(asked.of(other), answer);

// A failed read of an item that the page has left asks for nothing.
fails = true;
await asked.read(asks("A"));
fails = false;
await asked.read(asks("A"));
mock.timers.tick(5000);
assert.equal(again, 1);

// A task that no longer waits keeps no text of its earlier question.
await asked.read({ id: "A" });
assert.deepEqual(asked.of({ id: "A" }), nothing);

// A detail that opens again on the item that the answer was read for keeps it,
// and does not read it again.
const kept = asks("A");
asked.open(kept);
await asked.read(kept);
const before = reads;
asked.open(kept);
assert.deepEqual(asked.of(kept), answer);
await asked.read(kept);
assert.equal(reads, before);

// On a newer item it starts with nothing, and reads.
const newer = asks("A");
asked.open(newer);
assert.deepEqual(asked.of(newer), nothing);
await asked.read(newer);
assert.equal(reads, before + 1);
assert.deepEqual(asked.of(newer), answer);

// A read that answers after the detail opened again draws nothing, and its item
// does not count as answered: an opening on it reads again.
const slow = asks("A");
const pending = asked.read(slow);
const draws = drawn;
asked.open(asks("A"));
await pending;
assert.equal(drawn, draws);
const unanswered = reads;
asked.open(slow);
await asked.read(slow);
assert.equal(reads, unanswered + 1);
