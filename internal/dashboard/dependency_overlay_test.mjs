// dependency_overlay_test.mjs checks [dependencyPath]
// (static/dependency_overlay.js), the dependency line's own pure geometry:
// the curve between two chip rects, in the graph area's own coordinates
// (ACS-122). Neither touches the DOM, so node runs it directly — see
// TestDependencyOverlay, which shells out to it.

import assert from "node:assert/strict";
import { dependencyPairs, dependencyPath, relatedIds, relationRows } from "./static/dependency_overlay.js";

function rect(left, top, width, height) {
  return { left, top, right: left + width, bottom: top + height, width, height };
}

// two chips inside a graph area that starts at the viewport's origin, no
// scroll: the area-relative coordinates equal the viewport ones.
{
  const from = rect(10, 20, 100, 40); // right edge 110, mid-height 40
  const to = rect(300, 60, 100, 40); // left edge 300, mid-height 80
  const area = rect(0, 0, 1000, 1000);
  assert.equal(dependencyPath(from, to, area, 0, 0), "M110,40 C205,40 205,80 300,80");
}

// the graph area itself scrolled down within the page (its own top no
// longer at the viewport's origin): both rects still carry their true
// viewport position, so subtracting the area's own moves the path back to
// the area's coordinates, unaffected by where the area now sits on screen.
{
  const from = rect(10, -180, 100, 40); // was top:20 before a 200px page scroll
  const to = rect(300, -140, 100, 40);
  const area = rect(0, -200, 1000, 1000); // the area scrolled the same 200px
  assert.equal(dependencyPath(from, to, area, 0, 0), "M110,40 C205,40 205,80 300,80");
}

// a non-zero scroll offset inside the graph area itself (its own
// scrollLeft/scrollTop, e.g. a wide graph scrolled horizontally): added
// back on top, since the rects getBoundingClientRect reports already
// reflect that scroll having moved the chips out of view.
{
  const from = rect(10, 20, 100, 40);
  const to = rect(300, 60, 100, 40);
  const area = rect(0, 0, 1000, 1000);
  assert.equal(dependencyPath(from, to, area, 50, 5), "M160,45 C255,45 255,85 350,85");
}

// a stack is a dependency line of its own kind, base to stacked task, drawn
// both from the base's side and from the stacked task's side.
{
  const base = { id: "T-1", stacked_by: ["T-2"] };
  const top = { id: "T-2", stacked_on: "T-1", blocked_by: ["T-9"] };
  assert.deepEqual(dependencyPairs([base, top], top, false), [
    { from: "T-9", to: "T-2", kind: "blocks" },
    { from: "T-1", to: "T-2", kind: "stacked" },
  ]);
  assert.deepEqual(dependencyPairs([base, top], base, false), [{ from: "T-1", to: "T-2", kind: "stacked" }]);
  assert.deepEqual(dependencyPairs([base, top], undefined, false), []);
  assert.deepEqual(
    dependencyPairs([base, top], undefined, true).filter((p) => p.kind === "stacked"),
    [{ from: "T-1", to: "T-2", kind: "stacked" }],
  );
  assert.deepEqual([...relatedIds(base)], ["T-2"]);
  assert.deepEqual([...relatedIds(top)].sort(), ["T-1", "T-9"]);
  assert.deepEqual(relationRows(base), [{ label: "stacked by", ids: ["T-2"] }]);
  assert.deepEqual(relationRows(top), [
    { label: "blocked by", ids: ["T-9"] },
    { label: "stacked on", ids: ["T-1"] },
  ]);
}

console.log("ok");
