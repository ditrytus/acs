// grouping.js: the boxes of the dependency view — the label names the tasks
// are grouped by, in the order the human chose, and the tree of nested boxes
// that order makes from the shown tasks. None of it touches the DOM, so it
// runs, and is tested, under node (see grouping_test.mjs, run by
// TestGrouping). app.js owns the control and the storage.

import { boardLabelNames } from "./label_filter.js";

// UNGROUPABLE_NAMES are the label names the control never offers: the emoji
// of a task is a mark, not a category.
const UNGROUPABLE_NAMES = new Set(["emoji"]);

// groupableNames returns the names the group control offers, sorted: every
// label name the tasks carry except the ones in [UNGROUPABLE_NAMES], and
// every name already in order, so that a name no task carries any more can
// still be removed.
export function groupableNames(tasks, order) {
  const names = new Set(boardLabelNames(tasks).filter((n) => !UNGROUPABLE_NAMES.has(n)));
  for (const name of order) names.add(name);
  return [...names].sort();
}

// toggleGroupName returns order with name added at the end, or removed when
// it is in order already. The input is not changed.
export function toggleGroupName(order, name) {
  return order.includes(name) ? order.filter((n) => n !== name) : [...order, name];
}

// encodeGroupParam returns order as the value of the "group" parameter of the
// address: the names, each encodeURIComponent'd, joined with a comma.
export function encodeGroupParam(order) {
  return order.map(encodeURIComponent).join(",");
}

// decodeGroupParam is [encodeGroupParam]'s inverse. It returns null for a
// missing parameter, so that the caller can fall back on the stored choice,
// and [] for an empty one. A name that repeats stays once, at its first place.
export function decodeGroupParam(value) {
  if (value === null || value === undefined) return null;
  const names = value === "" ? [] : value.split(",").map((n) => decodeURIComponent(n));
  return names.filter((n, i) => n !== "" && names.indexOf(n) === i);
}

// groupTree returns the boxes of nodes (the nodes of [dependencyNodes]) for
// order, as {nodes, boxes}: the nodes that sit directly in this level, and a
// box for each distinct value of the level's name, in the order the values
// first appear, each box {id, name, value, nodes, boxes} of the same shape.
// A node sits in the deepest box its labels allow: it stops at the first name
// of order that it does not carry. A box without a node, directly or deeper,
// does not exist. The id of a box is its path of name=value pairs.
export function groupTree(nodes, order, parentId = "") {
  if (order.length === 0) return { nodes, boxes: [] };
  const [name, ...rest] = order;
  const direct = [];
  const byValue = new Map();
  for (const node of nodes) {
    const value = ((node.task && node.task.labels) || {})[name];
    if (value === undefined) {
      direct.push(node);
      continue;
    }
    if (!byValue.has(value)) byValue.set(value, []);
    byValue.get(value).push(node);
  }
  const boxes = [...byValue].map(([value, members]) => {
    const id = `${parentId}/${encodeURIComponent(name)}=${encodeURIComponent(value)}`;
    return { id, name, value, ...groupTree(members, rest, id) };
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
