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
