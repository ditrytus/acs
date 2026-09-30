// panel_resize.js: the resizing helper behind the right column, whose
// inner edge the human drags to choose a width (ACS-119); the column holds
// the Needs you tab and the task tab alike (ACS-146). [clampWidth] and [defaultWidth] are
// the pure width logic a drag, a window resize and a double-click reset
// all rest on; they touch no DOM, so they can run, and be tested, without
// a browser (see panel_resize_test.mjs, run through node by
// TestPanelResize in panel_resize_test.go). [wireResize] wires the DOM
// side — the pointer drag, the double-click reset, and the guarded
// localStorage choice — the same way for any panel; only the limits,
// the storage key and the element differ between them.

// clampWidth clamps a requested width to a panel's own limits: at least
// min, at most maxRatio of windowWidth. A window narrower than min itself
// cannot honour the minimum without overflowing the window, so the
// maximum wins instead.
export function clampWidth(width, windowWidth, min, maxRatio) {
  const max = windowWidth * maxRatio;
  if (max <= min) return max;
  return Math.min(Math.max(width, min), max);
}

// defaultWidth is a panel's width before any drag: the smaller of
// defaultPx and the window's own width, so it never overflows a narrow
// window either.
export function defaultWidth(windowWidth, defaultPx) {
  return Math.min(defaultPx, windowWidth);
}

// NEEDS_YOU_MIN_WIDTH is the Needs you column's narrowest allowed width,
// in pixels.
export const NEEDS_YOU_MIN_WIDTH = 240;

// NEEDS_YOU_MAX_WIDTH_RATIO is the Needs you column's widest allowed
// width, as a fraction of the window's own width.
export const NEEDS_YOU_MAX_WIDTH_RATIO = 0.6;

// NEEDS_YOU_DEFAULT_WIDTH is the Needs you column's width with no
// remembered choice, on a window wide enough to hold it, and after a
// double-click reset.
export const NEEDS_YOU_DEFAULT_WIDTH = 320;

// wireResize wires handle as el's own resize grip. A pointer drag sets
// el's width live — its "width" and "flex-basis" inline styles together,
// so it works whether el sits fixed or as a flex item,
// like the right column, whose sibling takes the rest — clamped with
// [clampWidth] to opts.min and opts.maxRatio of the window's own width.
// Release remembers the width in localStorage under opts.storageKey,
// guarded: a blocked storage just means the default every time. A
// double-click resets el to [defaultWidth] at opts.defaultPx and forgets
// the stored choice.
//
// handle sits on el's own edge nearer the rest of the page, so widening el
// means dragging the pointer away from it (a negative clientX delta) —
// the same geometry for any panel this wires. Pointer events, so a
// touch drag works the same as a mouse. Below opts.phoneBreakpoint el has
// no handle at all, matching style.css's own layout switch: pointerdown
// does nothing there, and the width is cleared instead of set, so the
// stylesheet's own rule applies.
//
// wireResize applies el's own initial width once by itself, and returns
// that same apply function so the caller can run it again — on a window
// resize.
export function wireResize(handle, el, opts) {
  const { min, maxRatio, defaultPx, storageKey, phoneBreakpoint } = opts;

  function stored() {
    try {
      const raw = localStorage.getItem(storageKey);
      const n = raw === null ? NaN : Number(raw);
      return Number.isFinite(n) && n > 0 ? n : null;
    } catch {
      return null;
    }
  }

  function setStored(px) {
    try {
      localStorage.setItem(storageKey, String(px));
    } catch {
      // a private window or blocked storage: the width just does not survive a reload.
    }
  }

  function clearStored() {
    try {
      localStorage.removeItem(storageKey);
    } catch {
      // blocked storage: nothing was stored to begin with.
    }
  }

  function isPhoneWidth() {
    return phoneBreakpoint != null && window.innerWidth <= phoneBreakpoint;
  }

  function setWidth(px) {
    el.style.width = `${px}px`;
    el.style.flexBasis = `${px}px`;
  }

  function apply() {
    if (isPhoneWidth()) {
      el.style.width = "";
      el.style.flexBasis = "";
      return;
    }
    const s = stored();
    const width = s != null ? clampWidth(s, window.innerWidth, min, maxRatio) : defaultWidth(window.innerWidth, defaultPx);
    setWidth(width);
  }

  let dragging = false;
  let dragStartX = 0;
  let dragStartWidth = 0;

  handle.addEventListener("pointerdown", (e) => {
    if (isPhoneWidth()) return;
    dragging = true;
    dragStartX = e.clientX;
    dragStartWidth = el.getBoundingClientRect().width;
    handle.setPointerCapture(e.pointerId);
    e.preventDefault();
  });

  handle.addEventListener("pointermove", (e) => {
    if (!dragging) return;
    const requested = dragStartWidth - (e.clientX - dragStartX);
    setWidth(clampWidth(requested, window.innerWidth, min, maxRatio));
  });

  const endDrag = () => {
    if (!dragging) return;
    dragging = false;
    setStored(Math.round(el.getBoundingClientRect().width));
  };
  handle.addEventListener("pointerup", endDrag);
  handle.addEventListener("pointercancel", endDrag);

  handle.addEventListener("dblclick", () => {
    clearStored();
    apply();
  });

  apply();
  return apply;
}
