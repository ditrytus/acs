// grouping.js: the boxes of the dependency view — the properties of a task
// the tasks are grouped by (a label, or one of the fixed properties of
// label_filter.js except id), in the order the human chose, and the tree of
// nested boxes that order makes from the shown tasks. None of it touches the
// DOM, so it runs, and is tested, under node (see grouping_test.mjs, run by
// TestGrouping). app.js owns the control and the storage.

import { FIXED_PROPERTIES, boardLabelNames, isLabelKey, labelKey, taskPropertyValue } from "./label_filter.js";

// UNGROUPABLE_NAMES are the label names the control never offers: the emoji
// of a task is a mark, not a category.
const UNGROUPABLE_NAMES = new Set(["emoji"]);

// GROUPABLE_FIXED are the fixed properties the control offers: a box for each
// task would say nothing, so id is left out.
const GROUPABLE_FIXED = FIXED_PROPERTIES.filter((p) => p !== "id");

// groupableKeys returns the property keys the group control offers: the fixed
// properties, then the label keys, sorted by name, in the order of the
// filter's own menu. Every label on the board is offered except the ones in
// [UNGROUPABLE_NAMES]; every key already in order is kept, so that a label no
// task carries any more can still be removed.
export function groupableKeys(tasks, order) {
  const labels = new Set(boardLabelNames(tasks).filter((n) => !UNGROUPABLE_NAMES.has(n)).map(labelKey));
  for (const key of order) if (isLabelKey(key)) labels.add(key);
  return [...GROUPABLE_FIXED, ...[...labels].sort()];
}

// toggleGroupKey returns order with key added at the end, or removed when it
// is in order already. The input is not changed.
export function toggleGroupKey(order, key) {
  return order.includes(key) ? order.filter((k) => k !== key) : [...order, key];
}

// groupKeyOf reads one name of the "group" parameter as a property key: a key
// of the control stays, and a bare name is a label, which is how a link from
// before the fixed properties was spelled.
function groupKeyOf(name) {
  return isLabelKey(name) || GROUPABLE_FIXED.includes(name) ? name : labelKey(name);
}

// encodeGroupParam returns order as the value of the "group" parameter of the
// address: the keys, each encodeURIComponent'd but for the colon of a label
// key, joined with a comma.
export function encodeGroupParam(order) {
  return order.map((k) => encodeURIComponent(k).replace(/%3A/g, ":")).join(",");
}

// decodeGroupParam is [encodeGroupParam]'s inverse, and reads a bare name as
// a label. It returns null for a missing parameter, so that the caller can
// fall back on the stored choice, and [] for an empty one. A key that repeats
// stays once, at its first place.
export function decodeGroupParam(value) {
  if (value === null || value === undefined) return null;
  const keys = value === "" ? [] : value.split(",").filter((n) => n !== "").map((n) => groupKeyOf(decodeURIComponent(n)));
  return keys.filter((k, i) => keys.indexOf(k) === i);
}

// boxTitle is the title of the box for value of key: the value, except for
// needs-you and priority, which read as words.
export function boxTitle(key, value) {
  if (key === "needs-you") return value === "yes" ? "needs you" : "does not need you";
  if (key === "priority") return value === "none" ? "no priority" : `P${value}`;
  return value;
}

// groupTree returns the boxes of nodes (the nodes of [dependencyNodes]) for
// order, as {nodes, boxes}: the nodes that sit directly in this level, and a
// box for each distinct value of the level's key, in the order the values
// first appear, each box {id, key, value, title, nodes, boxes} of the same
// shape. needs is the set of ids that need the human, for the needs-you key.
// A node sits in the deepest box its properties allow: it stops at the first
// key of order that it has no value for, which only a label can lack. A box
// without a node, directly or deeper, does not exist. The id of a box is its
// path of key=value pairs.
export function groupTree(nodes, order, needs = new Set(), parentId = "") {
  if (order.length === 0) return { nodes, boxes: [] };
  const [key, ...rest] = order;
  const direct = [];
  const byValue = new Map();
  for (const node of nodes) {
    const value = taskPropertyValue(node.task, key, needs);
    if (value === undefined) {
      direct.push(node);
      continue;
    }
    if (!byValue.has(value)) byValue.set(value, []);
    byValue.get(value).push(node);
  }
  const boxes = [...byValue].map(([value, members]) => {
    const id = `${parentId}/${encodeURIComponent(key)}=${encodeURIComponent(value)}`;
    return { id, key, value, title: boxTitle(key, value), ...groupTree(members, rest, needs, id) };
  });
  return { nodes: direct, boxes };
}

// treeSignature is a string that is equal for two trees with the same boxes
// holding the same nodes.
export function treeSignature(tree) {
  const nodes = tree.nodes.map((n) => n.task.id).join(",");
  const boxes = tree.boxes.map((b) => `${b.id}{${treeSignature(b)}}`).join(";");
  return `[${nodes}]${boxes}`;
}
