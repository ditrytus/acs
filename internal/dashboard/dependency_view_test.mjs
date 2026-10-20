// dependency_view_test.mjs checks static/dependency_view.js: which tasks the
// dependency view draws, its edges, the graph it gives to ELK and the way it
// reads ELK's result. None of it touches the DOM, so node runs it directly —
// see TestDependencyView, which shells out to it.

import assert from "node:assert/strict";
import { dependencyEdges, dependencyNodes, elkGraph, layoutResult, layoutSignature, pathData, readingOrder } from "./static/dependency_view.js";

const workflows = [
  {
    name: "delivery",
    statuses: [
      { name: "draft", category: "todo" },
      { name: "parked", category: "frozen" },
      { name: "done", category: "done", final: true },
      { name: "dropped", category: "done", final: true },
    ],
  },
];

function task(id, column, extra = {}) {
  return { id, workflow: "delivery", column, status: column, ...extra };
}

const all = () => true;
const ids = (nodes) => nodes.map((n) => n.task.id);

// open tasks are nodes; a done task is a node only where it touches one
{
  const tasks = [
    task("A", "draft"),
    task("B", "done", { blocks: ["A"] }),
    task("C", "done"),
    task("D", "dropped", { blocks: ["A"] }),
  ];
  const nodes = dependencyNodes({ tasks, workflows, matches: all, showFinished: false });
  assert.deepEqual(ids(nodes), ["A", "B"]);
  assert.equal(nodes[0].muted, false);
  assert.equal(nodes[1].muted, true);
  assert.equal(nodes[1].category, "done");
}

// show finished adds every done task, never a dropped one
{
  const tasks = [task("A", "draft"), task("C", "done"), task("D", "dropped")];
  const nodes = dependencyNodes({ tasks, workflows, matches: all, showFinished: true });
  assert.deepEqual(ids(nodes), ["A", "C"]);
}

// two done tasks that only touch each other stay out
{
  const tasks = [task("B", "done", { blocks: ["C"] }), task("C", "done", { blocked_by: ["B"] })];
  assert.deepEqual(ids(dependencyNodes({ tasks, workflows, matches: all, showFinished: false })), []);
}

// the label filter decides, for every task
{
  const tasks = [task("A", "draft"), task("B", "draft")];
  const nodes = dependencyNodes({ tasks, workflows, matches: (t) => t.id === "A", showFinished: false });
  assert.deepEqual(ids(nodes), ["A"]);
}

// a task in an interrupt takes the category of the column it is drawn in
{
  const tasks = [task("A", "parked", { status: "awaiting-decision" })];
  const [node] = dependencyNodes({ tasks, workflows, matches: all, showFinished: false });
  assert.equal(node.category, "frozen");
}

// edges: every kind, no duplicate, none to a task that is not a node
{
  const tasks = [
    task("A", "draft", { blocks: ["B"] }),
    task("B", "draft", { blocked_by: ["A"], after: ["C"], stacked_on: "A" }),
    task("C", "draft", { awaited_by: ["B"] }),
    task("X", "draft", { blocked_by: ["GONE"] }),
  ];
  const nodes = dependencyNodes({ tasks, workflows, matches: all, showFinished: false });
  assert.deepEqual(dependencyEdges(nodes), [
    { from: "A", to: "B", kind: "blocks" },
    { from: "A", to: "B", kind: "stacked" },
    { from: "C", to: "B", kind: "after" },
  ]);
}

// the ELK graph: a blocks edge goes east-out to west, any other east-out to east-in
{
  const tasks = [task("A", "draft"), task("B", "draft"), task("C", "draft")];
  const nodes = dependencyNodes({ tasks, workflows, matches: all, showFinished: false });
  const edges = [
    { from: "A", to: "B", kind: "blocks" },
    { from: "A", to: "C", kind: "after" },
  ];
  const sizes = new Map(tasks.map((t) => [t.id, { width: 190, height: 50 }]));
  const g = elkGraph(nodes, edges, sizes);
  assert.equal(g.layoutOptions["elk.direction"], "RIGHT");
  assert.equal(g.layoutOptions["elk.edgeRouting"], "ORTHOGONAL");
  assert.equal(g.children[0].layoutOptions["elk.portConstraints"], "FIXED_SIDE");
  assert.deepEqual(g.children[0].ports.map((p) => [p.id, p.layoutOptions["elk.port.side"]]), [
    ["A~w", "WEST"],
    ["A~eo", "EAST"],
    ["A~ei", "EAST"],
  ]);
  assert.deepEqual(g.edges.map((e) => [e.sources[0], e.targets[0]]), [
    ["A~eo", "B~w"],
    ["A~eo", "C~ei"],
  ]);
  const before = layoutSignature(nodes, edges, sizes);
  assert.equal(before, "A:190x50,B:190x50,C:190x50|A>B:blocks,A>C:after");
  sizes.set("B", { width: 190, height: 70 });
  assert.notEqual(layoutSignature(nodes, edges, sizes), before);
}

// reading ELK's result
{
  const result = {
    width: 400,
    height: 200,
    children: [
      { id: "B", x: 250, y: 0 },
      { id: "A", x: 16, y: 40 },
      { id: "C", x: 250, y: 90 },
    ],
    edges: [{ sections: [{ startPoint: { x: 1, y: 2 }, bendPoints: [{ x: 5, y: 2 }, { x: 5, y: 9 }], endPoint: { x: 8, y: 9 } }] }],
  };
  const r = layoutResult(result, [{}, {}]);
  assert.equal(r.width, 400);
  assert.equal(pathData(r.paths[0]), "M1,2 L5,2 L5,9 L8,9");
  assert.deepEqual(r.paths[1], []);
  assert.deepEqual(readingOrder(r.positions), ["A", "B", "C"]);
}
