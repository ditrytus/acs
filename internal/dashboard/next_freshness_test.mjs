// next_freshness_test.mjs checks [createFreshness] (next/freshness.js): when
// the new page says that the board answers, since when it does not, and when it
// last read the tasks. See TestNextFreshness, which shells out to it.
import assert from "node:assert/strict";
import { createFreshness } from "./next/freshness.js";

const says = (f) => [f.state(), f.answered, f.readAt];

// The page is up to date only with an open stream and a load that worked.
let f = createFreshness(100);
assert.deepEqual(says(f), ["connecting", 100, null]);
const first = f.load();
f.heard(110);
assert.equal(f.state(), "connecting");
first.ok(120);
assert.deepEqual(says(f), ["live", 120, 120]);

// A frame of the stream is an answer, but no read.
f.heard(130);
assert.deepEqual(says(f), ["live", 130, 120]);

// A broken stream is no answer. Neither is the stream's return alone: the page
// has yet to read what changed in between.
f.broke();
assert.deepEqual(says(f), ["lost", 130, 120]);
f.heard(200);
assert.deepEqual(says(f), ["lost", 130, 120]);
assert.equal(f.streaming, true);
f.load().ok(210);
assert.deepEqual(says(f), ["live", 210, 210]);

// A load that fails is no answer, and the frames that follow it are none either.
f.load().fail();
f.heard(230);
assert.deepEqual(says(f), ["lost", 210, 210]);
f.load().ok(240);
assert.deepEqual(says(f), ["live", 240, 240]);

// A load that started before the stream broke says nothing about the board after.
const stale = f.load();
f.broke();
stale.ok(300);
f.heard(310);
assert.deepEqual(says(f), ["lost", 240, 240]);

// An older load that ends after a newer one does not undo it.
f = createFreshness(0);
f.heard(1);
const older = f.load();
f.load().ok(2);
older.fail();
assert.equal(f.state(), "live");

// A first load that fails leaves a page that has read nothing.
f = createFreshness(0);
f.load().fail();
assert.deepEqual(says(f), ["lost", 0, null]);

// The filters read the clock of the page while the board answers. While it
// does not, that clock stands where it was when the answers stopped.
f = createFreshness(0);
assert.equal(f.asOf(5), 5);
f.heard(1);
f.load().ok(2);
assert.equal(f.asOf(10), 10);
f.broke(20);
f.broke(90);
f.load().fail(95);
assert.equal(f.asOf(100), 20);
f.heard(110);
f.load().ok(120);
assert.equal(f.asOf(130), 130);
f.load().fail(140);
assert.equal(f.asOf(150), 140);

// run gives the freshness each tick of the page's clock, one a second.
const run = (f, from, to) => {
  for (let at = from; at <= to; at += 1000) f.listen(at);
};

// A stream that stays open and gives no frame for 15 seconds is no answer. The
// count starts at the last frame, and the next frame and a read end the state.
f = createFreshness(0);
f.heard(0);
f.load().ok(0);
run(f, 1000, 5000);
f.heard(5000);
run(f, 6000, 19000);
assert.equal(f.state(), "live");
// listen says so once, so that the page opens its stream again.
assert.equal(f.listen(20000), true);
assert.equal(f.listen(21000), false);
assert.deepEqual(says(f), ["lost", 5000, 0]);
assert.equal(f.streaming, false);
f.heard(21000);
assert.equal(f.streaming, true);
f.load().ok(21001);
assert.deepEqual(says(f), ["live", 21001, 21001]);

// A read that started before the silence does not end it.
const held = f.load();
run(f, 22000, 36000);
held.ok(36001);
assert.equal(f.state(), "lost");

// A page that did not run, as on a machine that slept, says nothing of the
// server: its 15 seconds start again.
f = createFreshness(0);
f.heard(0);
f.load().ok(0);
f.listen(60000);
assert.equal(f.state(), "live");
run(f, 61000, 74000);
assert.equal(f.state(), "live");
f.listen(75000);
assert.equal(f.state(), "lost");

// A stream that has not opened is not silent.
f = createFreshness(0);
run(f, 1000, 30000);
assert.equal(f.state(), "connecting");
