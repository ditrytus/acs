// panel_resize_test.mjs checks the resize helper (static/panel_resize.js):
// [clampWidth]/[defaultWidth] at the right column's own limits (ACS-119) —
// the clamp that a drag and a window resize both apply, and the default a
// double-click reset restores. None of it touches the DOM, so node runs it
// directly — see TestPanelResize,
// which shells out to it.

import assert from "node:assert/strict";
import {
  clampWidth,
  defaultWidth,
  NEEDS_YOU_MIN_WIDTH,
  NEEDS_YOU_MAX_WIDTH_RATIO,
  NEEDS_YOU_DEFAULT_WIDTH,
} from "./static/panel_resize.js";

// the right column's limits (ACS-119): 240px to 60% of the window,
// default 320px.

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
