// drawer_resize.js: the task drawer's own resizing logic (ACS-105), kept
// apart from app.js because it touches no DOM — [clampDrawerWidth] and
// [defaultDrawerWidth] are what dragging its left edge, a window resize,
// and the double-click reset all decide, so they can run, and be tested,
// without a browser (see drawer_resize_test.mjs, run through node by
// TestDrawerResize in drawer_resize_test.go).

// DRAWER_MIN_WIDTH is the drawer's narrowest allowed width, in pixels.
export const DRAWER_MIN_WIDTH = 320;

// DRAWER_MAX_WIDTH_RATIO is the drawer's widest allowed width, as a
// fraction of the window's own width.
export const DRAWER_MAX_WIDTH_RATIO = 0.9;

// DRAWER_DEFAULT_WIDTH is the drawer's width with no remembered choice, on
// a window wide enough to hold it, and after a double-click reset.
export const DRAWER_DEFAULT_WIDTH = 480;

// clampDrawerWidth clamps a requested width to the drawer's limits: at
// least DRAWER_MIN_WIDTH, at most DRAWER_MAX_WIDTH_RATIO of windowWidth. A
// window narrower than DRAWER_MIN_WIDTH itself cannot honour the minimum
// without overflowing the window, so the maximum wins instead.
export function clampDrawerWidth(width, windowWidth) {
  const max = windowWidth * DRAWER_MAX_WIDTH_RATIO;
  if (max <= DRAWER_MIN_WIDTH) return max;
  return Math.min(Math.max(width, DRAWER_MIN_WIDTH), max);
}

// defaultDrawerWidth is the drawer's width before any drag: the smaller of
// DRAWER_DEFAULT_WIDTH and the window's own width (min(480px, 100vw)), so
// it never overflows a narrow window either.
export function defaultDrawerWidth(windowWidth) {
  return Math.min(DRAWER_DEFAULT_WIDTH, windowWidth);
}
