// dependency_overlay.js: the pure geometry behind one dependency line —
// [dependencyPath] alone decides the curve between two chips, from their
// own getBoundingClientRect rectangles, the graph area's rectangle and its
// current scroll offsets (ACS-122). Kept apart from app.js, which owns the
// DOM (finding the chips, walking the pairs, building the <path>
// elements), so the mapping itself can run, and be tested, without a
// browser — see dependency_overlay_test.mjs, run through node by
// TestDependencyOverlay.

// dependencyPath returns the "d" attribute of the curve from fromRect to
// toRect, in the graph area's own coordinates: each rect's viewport
// position, as getBoundingClientRect reports it, minus areaRect's own
// viewport position, plus the area's current scroll offsets. A scroll
// moves fromRect, toRect and areaRect by the same amount, so it cancels
// out of the subtraction — the scroll offsets are what re-adds it, so the
// path stays anchored to the area's scrolled content instead of snapping
// back to the viewport. The curve leaves fromRect's right edge and enters
// toRect's left edge, both at mid-height, matching the arrows already on
// screen (out of scope for ACS-122: their shape and colour are unchanged).
export function dependencyPath(fromRect, toRect, areaRect, scrollLeft, scrollTop) {
  const x1 = fromRect.right - areaRect.left + scrollLeft;
  const y1 = fromRect.top - areaRect.top + scrollTop + fromRect.height / 2;
  const x2 = toRect.left - areaRect.left + scrollLeft;
  const y2 = toRect.top - areaRect.top + scrollTop + toRect.height / 2;
  const mx = (x1 + x2) / 2;
  return `M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`;
}
