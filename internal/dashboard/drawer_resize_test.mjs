// drawer_resize_test.mjs checks the shared resize helper (static/drawer_
// resize.js): [clampDrawerWidth] and [defaultDrawerWidth], the drawer's own
// pure width logic (ACS-105), and [clampWidth]/[defaultWidth] at the Needs
// you column's own limits (ACS-119) — the clamp that a drag and a window
// resize both apply, and the default a double-click reset restores. None
// of it touches the DOM, so node runs it directly — see TestDrawerResize,
// which shells out to it.

import assert from "node:assert/strict";
import {
  clampWidth,
  defaultWidth,
  clampDrawerWidth,
  defaultDrawerWidth,
  DRAWER_MIN_WIDTH,
  DRAWER_DEFAULT_WIDTH,
  NEEDS_YOU_MIN_WIDTH,
  NEEDS_YOU_MAX_WIDTH_RATIO,
  NEEDS_YOU_DEFAULT_WIDTH,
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

// the Needs you column's own limits (ACS-119): 240px to 60% of the
// window, default 320px — the same [clampWidth]/[defaultWidth] the drawer
// uses above, at a different set of limits.

// within the limits, unchanged.
assert.equal(clampWidth(500, 1600, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), 500);

// below the minimum: raised to it.
assert.equal(clampWidth(100, 1600, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), NEEDS_YOU_MIN_WIDTH);

// above 60% of the window: lowered to it.
assert.equal(clampWidth(1200, 1600, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), 960);

// exactly at a limit: unchanged.
assert.equal(clampWidth(NEEDS_YOU_MIN_WIDTH, 1600, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), NEEDS_YOU_MIN_WIDTH);
assert.equal(clampWidth(960, 1600, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), 960);

// a window too narrow to fit the minimum at all: the 60% ceiling wins over
// the 240px floor.
assert.equal(clampWidth(500, 300, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), 180);
assert.equal(clampWidth(50, 300, NEEDS_YOU_MIN_WIDTH, NEEDS_YOU_MAX_WIDTH_RATIO), 180);

// a wide window gets the 320px default.
assert.equal(defaultWidth(1600, NEEDS_YOU_DEFAULT_WIDTH), NEEDS_YOU_DEFAULT_WIDTH);

// a window narrower than the default shrinks it to fit.
assert.equal(defaultWidth(200, NEEDS_YOU_DEFAULT_WIDTH), 200);

console.log("ok");
