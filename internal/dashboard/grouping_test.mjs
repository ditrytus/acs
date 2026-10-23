// grouping_test.mjs checks static/grouping.js: the names the group control
// offers, the order a click makes, the "group" parameter, and the tree of
// boxes. None of it touches the DOM — see TestGrouping, which shells out to
// it.

import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { boxTitle, decodeGroupParam, encodeGroupParam, groupTree, groupableKeys, toggleGroupKey, treeSignature } from "./static/grouping.js";
import { elkGraph, layoutResult } from "./static/dependency_view.js";

const node = (id, labels, rest = {}) => ({ task: { id, labels, ...rest }, category: "todo", muted: false });
const A = node("A", { label1: "value1", label2: "value1" });
const B = node("B", { label1: "value1", label2: "value2" });
const C = node("C", { label1: "value1", label2: "value2" });
const D = node("D", { label1: "value2" });
const nodes = [A, B, C, D];
const ids = (list) => list.map((n) => n.task.id);

// the fixed properties come first, id excepted; emoji is never offered; a key in the order always is
{
  const tasks = [{ labels: { emoji: "x", label1: "v" } }, { labels: { b: "1" } }];
  const fixed = ["status", "category", "type", "workflow", "needs-you", "priority"];
  assert.deepEqual(groupableKeys(tasks, []), [...fixed, "label:b", "label:label1"]);
  assert.deepEqual(groupableKeys(tasks, ["label:gone"]), [...fixed, "label:b", "label:gone", "label:label1"]);
}

// a click adds at the end, a second click removes
{
  assert.deepEqual(toggleGroupKey(["a"], "b"), ["a", "b"]);
  assert.deepEqual(toggleGroupKey(["a", "b"], "a"), ["b"]);
}

// the parameter round-trips, and a missing one is not an empty one
{
  assert.equal(encodeGroupParam(["label:a b", "label:c,d"]), "label:a%20b,label:c%2Cd");
  assert.deepEqual(decodeGroupParam(encodeGroupParam(["label:a b", "label:c,d"])), ["label:a b", "label:c,d"]);
  assert.equal(decodeGroupParam(null), null);
  assert.deepEqual(decodeGroupParam(""), []);
  assert.deepEqual(decodeGroupParam("label:a,label:b,label:a"), ["label:a", "label:b"]);
  // a bare name is a label; a fixed property keeps its name; id is a label
  assert.deepEqual(decodeGroupParam("initiative,status,id,label:status"), ["label:initiative", "status", "label:id", "label:status"]);
}

// no order makes no box
{
  const tree = groupTree(nodes, []);
  assert.deepEqual(ids(tree.nodes), ["A", "B", "C", "D"]);
  assert.equal(tree.boxes.length, 0);
}

// one name makes one level of boxes
{
  const tree = groupTree(nodes, ["label:label1"]);
  assert.deepEqual(tree.boxes.map((b) => [b.value, ids(b.nodes), b.boxes.length]), [
    ["value1", ["A", "B", "C"], 0],
    ["value2", ["D"], 0],
  ]);
}

// two names nest in order; a task without the first name sits at the top
{
  const tree = groupTree(nodes, ["label:label2", "label:label1"]);
  assert.deepEqual(ids(tree.nodes), ["D"]);
  const [v1, v2] = tree.boxes;
  assert.deepEqual([v1.value, v2.value], ["value1", "value2"]);
  assert.deepEqual(v2.boxes.map((b) => [b.value, ids(b.nodes)]), [["value1", ["B", "C"]]]);
  assert.equal(v2.boxes[0].id, "/label%3Alabel2=value2/label%3Alabel1=value1");
}

// a task stops at the first name it lacks, and a name nobody carries does nothing
{
  const tree = groupTree([D, A], ["label:label1", "label:label2"]);
  const value2 = tree.boxes.find((b) => b.value === "value2");
  assert.deepEqual(ids(value2.nodes), ["D"]);
  assert.deepEqual(ids(groupTree(nodes, ["label:none"]).nodes), ["A", "B", "C", "D"]);
}

// a fixed property boxes every task, by its value, with a readable title
{
  const tasks = [
    node("N", {}, { status: "new", category: "todo", priority: 3 }),
    node("O", {}, { status: "new", category: "done" }),
    node("P", { label1: "v" }, { status: "draft", category: "todo" }),
  ];
  const byStatus = groupTree(tasks, ["status", "label:label1"], new Set(["P"]));
  assert.deepEqual(byStatus.boxes.map((b) => [b.title, ids(b.nodes), ids(b.boxes.flatMap((x) => x.nodes))]), [
    ["new", ["N", "O"], []],
    ["draft", [], ["P"]],
  ]);
  const byNeeds = groupTree(tasks, ["needs-you"], new Set(["P"]));
  assert.deepEqual(byNeeds.boxes.map((b) => [b.title, ids(b.nodes)]), [["does not need you", ["N", "O"]], ["needs you", ["P"]]]);
  assert.deepEqual(groupTree(tasks, ["priority"]).boxes.map((b) => b.title), ["P3", "no priority"]);
  assert.deepEqual(groupTree(tasks, ["category"]).boxes.map((b) => b.title), ["todo", "finished"]);
  assert.equal(boxTitle("label:x", "v"), "v");
}

// the signature tells two trees apart
{
  assert.notEqual(treeSignature(groupTree(nodes, ["label:label1"])), treeSignature(groupTree(nodes, ["label:label2"])));
}

// ELK gets a compound node for each box and every edge on the root, and the
// result is read back as absolute places
{
  const tree = groupTree(nodes, ["label:label1"]);
  const sizes = new Map(nodes.map((n) => [n.task.id, { width: 190, height: 50 }]));
  const edges = [{ from: "A", to: "D", kind: "blocks" }];
  sizes.set("box:/label%3Alabel1=value1", { width: 60 });
  const graph = elkGraph(nodes, edges, sizes, tree);
  assert.equal(graph.layoutOptions["elk.hierarchyHandling"], "INCLUDE_CHILDREN");
  assert.deepEqual(graph.children.map((c) => c.id), ["box:/label%3Alabel1=value1", "box:/label%3Alabel1=value2"]);
  assert.equal(graph.children[0].labels, undefined, "the title is no ELK label: it would widen the left gap");
  assert.equal(graph.children[0].layoutOptions["elk.nodeSize.minimum"], "(84, 0)");
  assert.deepEqual(graph.children[0].children.map((c) => c.id), ["A", "B", "C"]);
  assert.equal(graph.edges.length, 1);

  const result = layoutResult(
    {
      width: 100,
      height: 100,
      children: [{ id: "box:/label%3Alabel1=value2", x: 10, y: 20, width: 80, height: 60, children: [{ id: "D", x: 5, y: 6 }] }],
      edges: [],
    },
    edges,
    tree,
  );
  assert.deepEqual(result.positions.get("D"), { x: 15, y: 26 });
  assert.deepEqual(result.boxes, [{ id: "/label%3Alabel1=value2", parent: "", title: "value2", x: 10, y: 20, width: 80, height: 60 }]);
}

// the real ELK: an arrow between two tasks in one box, at any depth, starts
// and ends on the ports of the chips, in the page's coordinates
{
  const require = createRequire(import.meta.url);
  const ELK = require("./static/vendor/elk-api.js");
  const { Worker } = require("./static/vendor/elk-worker.min.js");
  const elk = new ELK({ workerFactory: (url) => new Worker(url) });
  const nodes = [
    node("X", { g: "a" }),
    node("P", { g: "b", h: "c" }),
    node("Q", { g: "b", h: "c" }),
    node("R", { g: "b", h: "c" }),
  ];
  const edges = [
    { from: "P", to: "Q", kind: "blocks" },
    { from: "Q", to: "R", kind: "blocks" },
    { from: "X", to: "P", kind: "blocks" },
  ];
  const sizes = new Map(nodes.map((n) => [n.task.id, { width: 190, height: 50 }]));
  const tree = groupTree(nodes, ["label:g", "label:h"]);
  const laid = layoutResult(await elk.layout(elkGraph(nodes, edges, sizes, tree)), edges, tree);
  edges.forEach((e, i) => {
    const from = laid.positions.get(e.from);
    const to = laid.positions.get(e.to);
    const path = laid.paths[i];
    const start = path[0];
    const end = path[path.length - 1];
    assert.ok(Math.abs(start.x - (from.x + 190)) < 1.5 && start.y >= from.y && start.y <= from.y + 50, `${e.from}>${e.to} leaves ${e.from}`);
    assert.ok(Math.abs(end.x - to.x) < 1.5 && end.y >= to.y && end.y <= to.y + 50, `${e.from}>${e.to} lands on ${e.to}`);
  });
}

console.log("ok");
