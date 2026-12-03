// next_freshness_test.mjs checks [createFreshness] (next/freshness.js): when
// the new page says that the board answers, since when it does not, and how old
// its picture is. See TestNextFreshness, which shells out to it.
import assert from "node:assert/strict";
import { createFreshness } from "./next/freshness.js";

const says = (f) => [f.state(), f.answered, f.pictured];

// The page is up to date only with an open stream and a load that worked.
let f = createFreshness(100);
assert.deepEqual(says(f), ["connecting", 100, null]);
const first = f.load();
f.heard(110);
assert.equal(f.state(), "connecting");
first.ok(120);
assert.deepEqual(says(f), ["live", 120, 120]);

// A frame of the stream is an answer, but not a new picture.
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

// A first load that fails leaves a page with no picture.
f = createFreshness(0);
f.load().fail();
assert.deepEqual(says(f), ["lost", 0, null]);
