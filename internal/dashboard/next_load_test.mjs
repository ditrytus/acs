// next_load_test.mjs checks [createLoader] (next/load.js): the new page never
// replaces a newer load with an older one, and passes on the sequence number of
// the last event in what it drew. See TestNextLoad, which shells out to it.
import assert from "node:assert/strict";
import { createLoader, createProjectName } from "./next/load.js";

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

// After the first read, the loader asks for the changes since its last answer,
// replaces the changed tasks, drops the gone ones and adds the new ones at the
// end.
const since = [];
const states = [];
const queue = [];
const delta = (body, sequence, epoch) =>
  new Response(JSON.stringify(body), { headers: { "X-Acs-Sequence": sequence, "X-Acs-Epoch": epoch } });
const changes = createLoader({
  fetch: async (url) => {
    since.push(url);
    return queue.shift();
  },
  draw: (tasks) => states.push(tasks.map((t) => `${t.id}:${t.title}`)),
  mark: () => {},
});
queue.push(delta([{ id: "A", title: "a" }, { id: "B", title: "b" }], "3", "e1"));
await changes();
queue.push(delta({ full: false, tasks: [{ id: "B", title: "b2" }, { id: "C", title: "c" }], gone: ["A"] }, "5", "e1"));
await changes();
assert.deepEqual(states.at(-1), ["B:b2", "C:c"]);
queue.push(delta({ full: false, tasks: [], gone: [] }, "5", "e1"));
await changes();
assert.deepEqual(states.at(-1), ["B:b2", "C:c"]);

// A full answer, which a restarted server gives, replaces the whole list, and
// the next read names the new epoch.
queue.push(delta({ full: true, tasks: [{ id: "D", title: "d" }], gone: [] }, "9", "e2"));
await changes();
assert.deepEqual(states.at(-1), ["D:d"]);
queue.push(delta({ full: false, tasks: [], gone: [] }, "9", "e2"));
await changes();
assert.deepEqual(since, [
  "/api/tasks",
  "/api/tasks?since=3&epoch=e1",
  "/api/tasks?since=5&epoch=e1",
  "/api/tasks?since=5&epoch=e1",
  "/api/tasks?since=9&epoch=e2",
]);

// An older answer of changes that arrives after a newer one changes nothing.
const late = [];
const holds = [];
const race = createLoader({
  fetch: () => new Promise((resolve) => holds.push(resolve)),
  draw: (tasks) => late.push(tasks.map((t) => t.title)),
  mark: () => {},
});
const initial = race();
holds[0](delta([{ id: "A", title: "a" }], "1", "e"));
await initial;
const slow = race();
const fast = race();
holds[2](delta({ full: false, tasks: [{ id: "A", title: "newer" }], gone: [] }, "3", "e"));
await fast;
holds[1](delta({ full: false, tasks: [{ id: "A", title: "older" }], gone: [] }, "2", "e"));
await slow;
assert.deepEqual(late, [["a"], ["newer"]]);

// The name of the project is read until a read since the last change gave it,
// and an older answer never replaces a newer one.
{
  const answers = [];
  const taken = [];
  const projectName = createProjectName({
    fetch: () => new Promise((resolve) => answers.push(resolve)),
    take: (name) => taken.push(name),
  });
  const named = (name) => ({ ok: true, json: async () => ({ name }) });

  const failed = projectName.refresh();
  answers[0]({ ok: false, status: 500 });
  await assert.rejects(failed, /500/);
  const again = projectName.refresh();
  answers[1](named("demo"));
  await again;
  await projectName.refresh();
  assert.equal(answers.length, 2);

  projectName.changed();
  const older = projectName.refresh();
  projectName.changed();
  const newer = projectName.refresh();
  answers[3](named("newest"));
  await newer;
  answers[2](named("older"));
  await older;
  assert.deepEqual(taken, ["demo", "newest"]);
  await projectName.refresh();
  assert.equal(answers.length, 4);
}
