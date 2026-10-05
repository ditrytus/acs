// dependency_overlay_test.mjs checks [dependencyPath]
// (static/dependency_overlay.js), the dependency line's own pure geometry:
// the curve between two chip rects, in the graph area's own coordinates
// (ACS-122). Neither touches the DOM, so node runs it directly — see
// TestDependencyOverlay, which shells out to it.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { clearDrawnArrows, dependencyPairs, dependencyPath, landingOffsets, relatedIds, relationRows } from "./static/dependency_overlay.js";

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

// an after relation is a line of kind "after", from the awaited task to the
// waiting one, and a row of the relations box on both sides.
{
  const awaited = { id: "T-1", awaited_by: ["T-2"] };
  const waiting = { id: "T-2", after: ["T-1"] };
  const want = [{ from: "T-1", to: "T-2", kind: "after" }];
  assert.deepEqual(dependencyPairs([awaited, waiting], awaited, false), want);
  assert.deepEqual(dependencyPairs([awaited, waiting], waiting, false), want);
  assert.deepEqual(dependencyPairs([awaited, waiting], undefined, true), want);
  assert.deepEqual([...relatedIds(awaited)], ["T-2"]);
  assert.deepEqual([...relatedIds(waiting)], ["T-1"]);
  assert.deepEqual(relationRows(awaited), [{ label: "awaited by", ids: ["T-2"] }]);
  assert.deepEqual(relationRows(waiting), [{ label: "after", ids: ["T-1"] }]);
}

// an after line (and a stack, which draws as one) leaves the first chip's
// right-centre and lands on the dependent's right-centre, both control
// points right of the larger right edge.
{
  const a = rect(10, 20, 100, 40); // right 110, mid 40
  const b = rect(300, 60, 100, 40); // right 400, mid 80
  const area = rect(0, 0, 1000, 1000);
  for (const kind of ["after", "stacked"]) {
    assert.equal(dependencyPath(a, b, area, 0, 0, kind), "M110,40 C440,40 440,80 400,80");
  }
  // the dependent sits left of the first chip: the loop clears the larger edge.
  assert.equal(dependencyPath(b, a, area, 0, 0, "after"), "M400,80 C440,80 440,40 110,40");
  assert.equal(dependencyPath(a, b, area, 0, 0, "blocks"), "M110,40 C205,40 205,80 300,80");
}

// lines landing on one edge are spread; a lone line, or one per edge, is not.
{
  const pairs = [
    { from: "A", to: "C", kind: "blocks" },
    { from: "B", to: "C", kind: "blocks" },
    { from: "A", to: "C", kind: "after" },
    { from: "A", to: "D", kind: "blocks" },
  ];
  assert.deepEqual(landingOffsets(pairs), [-2, 2, 0, 0]);
  const a = rect(10, 20, 100, 40);
  const b = rect(300, 60, 100, 40);
  const area = rect(0, 0, 1000, 1000);
  assert.equal(dependencyPath(a, b, area, 0, 0, "blocks", -2), "M110,40 C205,40 205,78 300,78");
}

// a redraw removes the drawn arrows and keeps the marker triangles in <defs>
{
  const node = (tagName, children = []) => {
    const n = { tagName, children, parent: null, remove() { n.parent.children = n.parent.children.filter((c) => c !== n); } };
    children.forEach((c) => { c.parent = n; });
    return n;
  };
  const markers = ["dep-arrow", "dep-arrow-blocks", "edge-arrow"].map(() => node("marker", [node("path")]));
  const defs = node("defs", markers);
  const svg = node("svg", [defs]);
  for (let draw = 0; draw < 2; draw++) {
    clearDrawnArrows(svg);
    for (let i = 0; i < 3; i++) { const p = node("path"); p.parent = svg; svg.children.push(p); }
  }
  clearDrawnArrows(svg);
  assert.deepEqual(svg.children, [defs]);
  for (const m of markers) assert.equal(m.children.length, 1);
}

// no style rule for the overlay's paths reaches the triangle inside a marker
{
  const css = readFileSync(new URL("./static/style.css", import.meta.url), "utf8");
  assert.doesNotMatch(css, /#dependency-overlay\s+path/);
  assert.match(css, /#dependency-overlay > path\s*\{/);
}

console.log("ok");
