// grouping_test.mjs checks static/grouping.js: the names the group control
// offers, the order a click makes, the "group" parameter, and the tree of
// boxes. None of it touches the DOM — see TestGrouping, which shells out to
// it.

import assert from "node:assert/strict";
import { decodeGroupParam, encodeGroupParam, groupTree, groupableNames, toggleGroupName, treeSignature } from "./static/grouping.js";
import { elkGraph, layoutResult } from "./static/dependency_view.js";

const node = (id, labels) => ({ task: { id, labels }, category: "todo", muted: false });
const A = node("A", { label1: "value1", label2: "value1" });
const B = node("B", { label1: "value1", label2: "value2" });
const C = node("C", { label1: "value1", label2: "value2" });
const D = node("D", { label1: "value2" });
const nodes = [A, B, C, D];
const ids = (list) => list.map((n) => n.task.id);

// the emoji label is never offered; a name in the order always is
{
  const tasks = [{ labels: { emoji: "x", label1: "v" } }, { labels: { b: "1" } }];
  assert.deepEqual(groupableNames(tasks, []), ["b", "label1"]);
  assert.deepEqual(groupableNames(tasks, ["gone"]), ["b", "gone", "label1"]);
}

// a click adds at the end, a second click removes
{
  assert.deepEqual(toggleGroupName(["a"], "b"), ["a", "b"]);
  assert.deepEqual(toggleGroupName(["a", "b"], "a"), ["b"]);
}

// the parameter round-trips, and a missing one is not an empty one
{
  assert.equal(encodeGroupParam(["a b", "c,d"]), "a%20b,c%2Cd");
  assert.deepEqual(decodeGroupParam(encodeGroupParam(["a b", "c,d"])), ["a b", "c,d"]);
  assert.equal(decodeGroupParam(null), null);
  assert.deepEqual(decodeGroupParam(""), []);
  assert.deepEqual(decodeGroupParam("a,b,a"), ["a", "b"]);
}

// no order makes no box
{
  const tree = groupTree(nodes, []);
  assert.deepEqual(ids(tree.nodes), ["A", "B", "C", "D"]);
  assert.equal(tree.boxes.length, 0);
}

// one name makes one level of boxes
{
  const tree = groupTree(nodes, ["label1"]);
  assert.deepEqual(tree.boxes.map((b) => [b.value, ids(b.nodes), b.boxes.length]), [
    ["value1", ["A", "B", "C"], 0],
    ["value2", ["D"], 0],
  ]);
}

// two names nest in order; a task without the first name sits at the top
{
  const tree = groupTree(nodes, ["label2", "label1"]);
  assert.deepEqual(ids(tree.nodes), ["D"]);
  const [v1, v2] = tree.boxes;
  assert.deepEqual([v1.value, v2.value], ["value1", "value2"]);
  assert.deepEqual(v2.boxes.map((b) => [b.value, ids(b.nodes)]), [["value1", ["B", "C"]]]);
  assert.equal(v2.boxes[0].id, "/label2=value2/label1=value1");
}

// a task stops at the first name it lacks, and a name nobody carries does nothing
{
  const tree = groupTree([D, A], ["label1", "label2"]);
  const value2 = tree.boxes.find((b) => b.value === "value2");
  assert.deepEqual(ids(value2.nodes), ["D"]);
  assert.deepEqual(ids(groupTree(nodes, ["none"]).nodes), ["A", "B", "C", "D"]);
}

// the signature tells two trees apart
{
  assert.notEqual(treeSignature(groupTree(nodes, ["label1"])), treeSignature(groupTree(nodes, ["label2"])));
}

// ELK gets a compound node for each box and every edge on the root, and the
// result is read back as absolute places
{
  const tree = groupTree(nodes, ["label1"]);
  const sizes = new Map(nodes.map((n) => [n.task.id, { width: 190, height: 50 }]));
  const edges = [{ from: "A", to: "D", kind: "blocks" }];
  const graph = elkGraph(nodes, edges, sizes, tree);
  assert.equal(graph.layoutOptions["elk.hierarchyHandling"], "INCLUDE_CHILDREN");
  assert.deepEqual(graph.children.map((c) => c.id), ["box:/label1=value1", "box:/label1=value2"]);
  assert.equal(graph.children[0].labels[0].text, "value1");
  assert.deepEqual(graph.children[0].children.map((c) => c.id), ["A", "B", "C"]);
  assert.equal(graph.edges.length, 1);

  const result = layoutResult(
    {
      width: 100,
      height: 100,
      children: [{ id: "box:/label1=value2", x: 10, y: 20, width: 80, height: 60, children: [{ id: "D", x: 5, y: 6 }] }],
      edges: [],
    },
    edges,
    tree,
  );
  assert.deepEqual(result.positions.get("D"), { x: 15, y: 26 });
  assert.deepEqual(result.boxes, [{ id: "/label1=value2", parent: "", value: "value2", x: 10, y: 20, width: 80, height: 60 }]);
}

console.log("ok");
