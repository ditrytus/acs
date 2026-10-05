// dependency_overlay.js: the pure geometry behind one dependency line —
// [dependencyPath] alone decides the curve between two chips, from their
// own getBoundingClientRect rectangles, the graph area's rectangle and its
// current scroll offsets (ACS-122). Kept apart from app.js, which owns the
// DOM (finding the chips, walking the pairs, building the <path>
// elements), so the mapping itself can run, and be tested, without a
// browser — see dependency_overlay_test.mjs, run through node by
// TestDependencyOverlay.

// RIGHT_LOOP is how far right of both chips the curve of an "after" line
// bends before it comes back into the dependent's right edge, and
// LANE_STEP the vertical gap between two lines that land on one edge.
export const RIGHT_LOOP = 40;
export const LANE_STEP = 4;

// dependencyPath returns the "d" attribute of the curve from fromRect to
// toRect, in the graph area's own coordinates: each rect's viewport
// position, as getBoundingClientRect reports it, minus areaRect's own
// viewport position, plus the area's current scroll offsets. A scroll
// moves fromRect, toRect and areaRect by the same amount, so it cancels
// out of the subtraction — the scroll offsets are what re-adds it, so the
// path stays anchored to the area's scrolled content instead of snapping
// back to the viewport (ACS-122).
//
// The curve always leaves fromRect's right edge at mid-height. For kind
// "blocks" it enters toRect's left edge ("cannot start before it ends");
// for any other kind it loops out to the right of both rects and enters
// toRect's right edge ("cannot end before it ends"). Both ends have
// horizontal tangents. toDy shifts the landing point vertically, so lines
// that land on one edge do not share a point.
export function dependencyPath(fromRect, toRect, areaRect, scrollLeft, scrollTop, kind = "blocks", toDy = 0) {
  const x1 = fromRect.right - areaRect.left + scrollLeft;
  const y1 = fromRect.top - areaRect.top + scrollTop + fromRect.height / 2;
  const y2 = toRect.top - areaRect.top + scrollTop + toRect.height / 2 + toDy;
  if (kind === "blocks") {
    const x2 = toRect.left - areaRect.left + scrollLeft;
    const mx = (x1 + x2) / 2;
    return `M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`;
  }
  const x2 = toRect.right - areaRect.left + scrollLeft;
  const cx = Math.max(x1, x2) + RIGHT_LOOP;
  return `M${x1},${y1} C${cx},${y1} ${cx},${y2} ${x2},${y2}`;
}

// landingOffsets returns, for each pair of pairs, the vertical shift of
// its landing point: pairs that land on the same edge of the same task
// (left for "blocks", right for the other kinds) are spread LANE_STEP
// apart around the edge's centre; a lone pair gets 0.
export function landingOffsets(pairs) {
  const groups = new Map();
  pairs.forEach((p, i) => {
    const key = `${p.to}|${p.kind === "blocks" ? "left" : "right"}`;
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(i);
  });
  const offsets = new Array(pairs.length).fill(0);
  for (const idx of groups.values()) {
    idx.forEach((i, n) => {
      offsets[i] = (n - (idx.length - 1) / 2) * LANE_STEP;
    });
  }
  return offsets;
}

// blockerIdsOf returns every task id that task waits on: its declared
// blocked_by, plus waits_for — which also carries the one task a task in a
// [profile.InterruptTask] interrupt waits on (task.column !== task.status),
// a relationship blocked_by alone does not show.
export function blockerIdsOf(task) {
  return new Set([...(task.blocked_by || []), ...(task.waits_for || [])]);
}

// relatedIds returns the ids of every task that task is related to: its
// blockers, the tasks it blocks, its base (stacked_on), the tasks
// stacked on it (stacked_by), the tasks it finishes after (after) and the
// tasks that finish after it (awaited_by).
export function relatedIds(task) {
  const ids = new Set(blockerIdsOf(task));
  for (const id of task.blocks || []) ids.add(id);
  if (task.stacked_on) ids.add(task.stacked_on);
  for (const id of task.stacked_by || []) ids.add(id);
  for (const id of task.after || []) ids.add(id);
  for (const id of task.awaited_by || []) ids.add(id);
  return ids;
}

// dependencyPairs returns the lines to draw, each {from, to, kind}, from
// the task that must come first to the task that waits on it. kind is
// "blocks" for a blocker, "stacked" for a base and its stacked task, and
// "after" for a task in an after list; the page draws a stacked line like an after line. With allDeps set, the lines are those of
// every task of tasks; otherwise, those of the one task selected, or none.
export function dependencyPairs(tasks, selected, allDeps) {
  const pairs = [];
  if (allDeps) {
    for (const t of tasks) {
      for (const b of blockerIdsOf(t)) pairs.push({ from: b, to: t.id, kind: "blocks" });
      if (t.stacked_on) pairs.push({ from: t.stacked_on, to: t.id, kind: "stacked" });
      for (const a of t.after || []) pairs.push({ from: a, to: t.id, kind: "after" });
    }
  } else if (selected) {
    for (const b of blockerIdsOf(selected)) pairs.push({ from: b, to: selected.id, kind: "blocks" });
    for (const bl of selected.blocks || []) pairs.push({ from: selected.id, to: bl, kind: "blocks" });
    if (selected.stacked_on) pairs.push({ from: selected.stacked_on, to: selected.id, kind: "stacked" });
    for (const x of selected.stacked_by || []) pairs.push({ from: selected.id, to: x, kind: "stacked" });
    for (const a of selected.after || []) pairs.push({ from: a, to: selected.id, kind: "after" });
    for (const x of selected.awaited_by || []) pairs.push({ from: selected.id, to: x, kind: "after" });
  }
  return pairs;
}

// relationRows returns the rows of the task tab's relations box, each
// {label, ids}, for the lists a task has.
export function relationRows(task) {
  const rows = [];
  if ((task.blocked_by || []).length) rows.push({ label: "blocked by", ids: task.blocked_by });
  if ((task.blocks || []).length) rows.push({ label: "blocks", ids: task.blocks });
  if (task.stacked_on) rows.push({ label: "stacked on", ids: [task.stacked_on] });
  if ((task.stacked_by || []).length) rows.push({ label: "stacked by", ids: task.stacked_by });
  if ((task.after || []).length) rows.push({ label: "after", ids: task.after });
  if ((task.awaited_by || []).length) rows.push({ label: "awaited by", ids: task.awaited_by });
  return rows;
}

/**
 * clearDrawnArrows removes the arrows a redraw drew: the direct <path>
 * children of the overlay svg. A <path> inside <defs> is an arrowhead
 * triangle, and stays.
 */
export function clearDrawnArrows(svg) {
  for (const el of Array.from(svg.children)) {
    if (el.tagName === "path") el.remove();
  }
}
