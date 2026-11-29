// next_load_test.mjs checks [createLoader] (next/load.js): the new page never
// replaces a newer load with an older one, and passes on the sequence number of
// the last event in what it drew. See TestNextLoad, which shells out to it.
import assert from "node:assert/strict";
import { createLoader } from "./next/load.js";

const answer = (tasks, sequence) => new Response(JSON.stringify(tasks), { headers: { "X-Acs-Sequence": sequence } });

const drawn = [];
const marked = [];
const waiting = [];
const load = createLoader({
  fetch: () => new Promise((resolve) => waiting.push(resolve)),
  draw: (tasks) => drawn.push(tasks),
  mark: (sequence) => marked.push(sequence),
});

// An older load that ends after a newer one draws nothing.
const older = load();
const newer = load();
waiting[1](answer(["new"], "7"));
await newer;
waiting[0](answer(["old"], "5"));
await older;
assert.deepEqual(drawn, [["new"]]);
assert.deepEqual(marked, ["7"]);

// A load that ends before a newer one does draws, so that a steady stream of
// events cannot keep the page from drawing.
const first = load();
const second = load();
waiting[2](answer(["first"], "8"));
await first;
assert.deepEqual(drawn, [["new"], ["first"]]);
waiting[3](answer(["second"], "9"));
await second;
assert.deepEqual(marked, ["7", "8", "9"]);

// A refused read draws nothing and rejects.
const refused = load();
waiting[4](new Response("no", { status: 500 }));
await assert.rejects(refused, /500/);
assert.equal(drawn.length, 3);
