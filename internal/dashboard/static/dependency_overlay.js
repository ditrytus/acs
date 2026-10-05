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
// "after" for a task in an after list; the page draws a stacked line dashed. With allDeps set, the lines are those of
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
