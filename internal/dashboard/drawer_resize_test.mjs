// drawer_resize_test.mjs checks [clampDrawerWidth] and [defaultDrawerWidth]
// (static/drawer_resize.js), the drawer's own pure width logic: the clamp
// that a drag and a window resize both apply, and the default a
// double-click reset restores (ACS-105). Neither touches the DOM, so node
// runs them directly — see TestDrawerResize, which shells out to it.

import assert from "node:assert/strict";
import {
  clampDrawerWidth,
  defaultDrawerWidth,
  DRAWER_MIN_WIDTH,
  DRAWER_DEFAULT_WIDTH,
} from "./static/drawer_resize.js";

// within the limits, the requested width passes through unchanged.
assert.equal(clampDrawerWidth(600, 1600), 600);

// below the minimum: raised to it.
assert.equal(clampDrawerWidth(100, 1600), DRAWER_MIN_WIDTH);

// above 90% of the window: lowered to it.
assert.equal(clampDrawerWidth(2000, 1600), 1440);

// exactly at a limit: unchanged.
assert.equal(clampDrawerWidth(DRAWER_MIN_WIDTH, 1600), DRAWER_MIN_WIDTH);
assert.equal(clampDrawerWidth(1440, 1600), 1440);

// a window too narrow to fit the minimum at all: the 90% ceiling wins over
// the 320px floor, so the drawer never overflows the window (a 1600px
// window shrunk to 300px, the remembered 600px request clamps down).
assert.equal(clampDrawerWidth(600, 300), 270);
assert.equal(clampDrawerWidth(50, 300), 270);

// a wide window gets the 480px default.
assert.equal(defaultDrawerWidth(1600), DRAWER_DEFAULT_WIDTH);

// a window narrower than the default shrinks it to fit (min(480px, 100vw)).
assert.equal(defaultDrawerWidth(400), 400);

console.log("ok");
