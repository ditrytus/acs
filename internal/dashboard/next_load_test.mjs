// next_load_test.mjs checks [createLoader] (next/load.js): the new page draws
// the latest load only, and says how far it drew when the answer says so. See
// TestNextLoad, which shells out to it.
import assert from "node:assert/strict";
import { createLoader } from "./next/load.js";

const answer = (tasks, sequence) =>
  new Response(JSON.stringify(tasks), { headers: sequence ? { "X-Acs-Sequence": sequence } : {} });

const drawn = [];
const marked = [];
const waiting = [];
const load = createLoader({
  fetch: () => new Promise((resolve) => waiting.push(resolve)),
  draw: (tasks) => drawn.push(tasks),
  mark: (sequence) => marked.push(sequence),
});

// A load that a newer load overtook draws nothing, whichever ends first.
const older = load();
const newer = load();
waiting[1](answer(["new"], "7"));
await newer;
waiting[0](answer(["old"], "5"));
await older;
assert.deepEqual(drawn, [["new"]]);
assert.deepEqual(marked, ["7"]);

// An answer without the header draws, and marks nothing.
const bare = load();
waiting[2](answer(["bare"]));
await bare;
assert.deepEqual(drawn, [["new"], ["bare"]]);
assert.deepEqual(marked, ["7"]);

// A refused read draws nothing and rejects.
const refused = load();
waiting[3](new Response("no", { status: 500 }));
await assert.rejects(refused, /500/);
assert.equal(drawn.length, 2);
