// load_order_test.mjs checks [createLoadOrder] and [drawnSequence]
// (static/load_order.js): the page never goes back to an older load, and
// says no more than every answer of a load covers. See TestLoadOrder, which
// shells out to it.
import assert from "node:assert/strict";
import { createLoadOrder, drawnSequence } from "./static/load_order.js";

// A load that ends after a newer one was applied is dropped.
const order = createLoadOrder();
const older = order.start();
const newer = order.start();
assert.equal(order.apply(newer), true);
assert.equal(order.apply(older), false);

// A load that was applied is superseded once a newer one is.
const next = createLoadOrder();
const first = next.start();
assert.equal(next.apply(first), true);
assert.equal(next.superseded(first), false);
assert.equal(next.apply(next.start()), true);
assert.equal(next.superseded(first), true);

// Loads that end in the order they began are all applied.
const calm = createLoadOrder();
assert.equal(calm.apply(calm.start()), true);
assert.equal(calm.apply(calm.start()), true);

// The answers of one load can come from different states of the log.
assert.equal(drawnSequence([7, 5, 6]), 5);
