// dependency_view.js: what the dependency view draws and how it asks ELK to
// lay it out — which tasks are nodes, which dependencies are edges, the graph
// ELK takes and the arrows it returns. It touches no DOM, so it can run, and
// be tested, without a browser (see dependency_view_test.mjs, run through node
// by TestDependencyView). app.js owns the chips, the measuring and the SVG.

import { dependencyPairs, relatedIds } from "./dependency_overlay.js";
import { treeSignature } from "./grouping.js";

// DROPPED_STATUS is the name of the final status whose tasks were not done
// but given up. The engine has no flag for it; the page leaves such a task
// out of the dependency view.
export const DROPPED_STATUS = "dropped";

// statusOf returns the profile's status that task's chip is drawn under:
// the status of its column, which is its own status unless it waits in an
// interrupt. It returns undefined for a task of an unknown workflow.
export function statusOf(workflows, task) {
  const wf = workflows.find((w) => w.name === task.workflow);
  return wf && wf.statuses.find((s) => s.name === task.column);
}

// FINISHED_ALL is the value of the finished choice that draws every finished
// task. The other values are whole numbers of hops, 0 or more.
export const FINISHED_ALL = "all";

// DEFAULT_FINISHED is the finished choice of a page with none stored.
export const DEFAULT_FINISHED = 1;

// parseFinished returns the finished choice that text names: a whole number
// of hops, or FINISHED_ALL. It returns null for any other text.
export function parseFinished(text) {
  if (text === FINISHED_ALL) return FINISHED_ALL;
  if (typeof text === "string" && /^\d+$/.test(text.trim())) return Number(text);
  return null;
}

// dependencyNodes returns the tasks the dependency view draws, each as
// {task, category, muted}, in the order of tasks. matches says which tasks
// pass the label filter. A task that is not final is a node. A final task is
// a node, muted, when finished is FINISHED_ALL, or when some path of at most
// finished edges joins it to a task that is not final and every task between
// is a final task that is a node by the same rule: a breadth-first walk from
// the open tasks over dependencies in both directions, through final tasks
// only. A dropped task never is a node, and the walk does not pass through it.
export function dependencyNodes({ tasks, workflows, matches, finished }) {
  const info = new Map();
  for (const task of tasks) {
    if (!matches(task)) continue;
    const status = statusOf(workflows, task);
    const final = status ? Boolean(status.final) : false;
    if (final && status.name === DROPPED_STATUS) continue;
    info.set(task.id, { task, category: status ? status.category : task.category, final });
  }
  const neighbours = new Map([...info.keys()].map((id) => [id, new Set()]));
  for (const [id, node] of info) {
    for (const other of relatedIds(node.task)) {
      if (!info.has(other)) continue;
      neighbours.get(id).add(other);
      neighbours.get(other).add(id);
    }
  }
  const reached = new Set();
  let frontier = [...info.values()].filter((n) => !n.final).map((n) => n.task.id);
  const limit = finished === FINISHED_ALL ? Infinity : finished;
  for (let depth = 1; depth <= limit && frontier.length > 0; depth++) {
    const next = [];
    for (const id of frontier) {
      for (const other of neighbours.get(id)) {
        const node = info.get(other);
        if (!node || !node.final || reached.has(other)) continue;
        reached.add(other);
        next.push(other);
      }
    }
    frontier = next;
  }
  const nodes = [];
  for (const node of info.values()) {
    if (!node.final) nodes.push({ ...node, muted: false });
    else if (finished === FINISHED_ALL || reached.has(node.task.id)) nodes.push({ ...node, muted: true });
  }
  return nodes;
}

// dependencyEdges returns the arrows to draw, each {from, to, kind}: the
// pairs of [dependencyPairs] with every dependency, without a duplicate and
// without a pair whose end is not one of nodes.
export function dependencyEdges(nodes) {
  const ids = new Set(nodes.map((n) => n.task.id));
  const seen = new Set();
  const edges = [];
  for (const pair of dependencyPairs(nodes.map((n) => n.task), null, true)) {
    if (!ids.has(pair.from) || !ids.has(pair.to)) continue;
    const key = `${pair.from}|${pair.to}|${pair.kind}`;
    if (seen.has(key)) continue;
    seen.add(key);
    edges.push(pair);
  }
  return edges;
}

// LAYOUT_OPTIONS are the options of the layered algorithm: layers from left
// to right, arrows at right angles. The connected parts of the graph are not
// packed apart, so every task sits in the layer that its dependencies give
// it, and a new task does not move the others into another arrangement.
export const LAYOUT_OPTIONS = {
  "elk.algorithm": "layered",
  "elk.direction": "RIGHT",
  "elk.edgeRouting": "ORTHOGONAL",
  "elk.separateConnectedComponents": "false",
  "elk.hierarchyHandling": "INCLUDE_CHILDREN",
  "elk.padding": "[top=16,left=16,bottom=16,right=16]",
  "elk.spacing.nodeNode": "20",
  "elk.layered.spacing.nodeNodeBetweenLayers": "56",
  "elk.layered.spacing.edgeNodeBetweenLayers": "24",
  "elk.layered.spacing.edgeEdgeBetweenLayers": "10",
};

const portId = (id, port) => `${id}~${port}`;

// BOX_GAP is the gap between a box's edge and its content on the left, the
// right and the bottom. BOX_TITLE_HEIGHT is the height of the title line the
// page draws in the top padding; ELK gets no label for a box, so the title
// never widens a side.
export const BOX_GAP = 12;
export const BOX_TITLE_HEIGHT = 16;
const BOX_PADDING = `[top=${BOX_GAP + BOX_TITLE_HEIGHT},left=${BOX_GAP},bottom=${BOX_GAP},right=${BOX_GAP}]`;

// elkGraph returns the graph that ELK lays out. Each node has three ports on
// fixed sides: west for the arrows that land from a blocker, east-out for
// the arrows that leave, east-in for the arrows that land from an earlier
// task or a base. So a blocker's layer comes before the layer of what it
// blocks, and a later task's right edge is right of the earlier one's.
// sizes maps a task id to the measured {width, height} of its chip, and
// the id of a box ("box:" and its id) to the {width} of its drawn title. tree
// is the boxes of [groupTree]: each is a compound node holding its nodes and
// its boxes, as wide as its title at least. Every edge joins the
// ports of two tasks, and hierarchyHandling INCLUDE_CHILDREN lays the whole
// hierarchy out as one layered graph, so the layers hold across boxes. Without
// a tree, the nodes are all on the root.
export function elkGraph(nodes, edges, sizes, tree = { nodes, boxes: [] }) {
  const taskNode = ({ task }) => {
    const { width, height } = sizes.get(task.id);
    return {
      id: task.id,
      width,
      height,
      layoutOptions: { "elk.portConstraints": "FIXED_SIDE" },
      ports: [
        { id: portId(task.id, "w"), layoutOptions: { "elk.port.side": "WEST" } },
        { id: portId(task.id, "eo"), layoutOptions: { "elk.port.side": "EAST" } },
        { id: portId(task.id, "ei"), layoutOptions: { "elk.port.side": "EAST" } },
      ],
    };
  };
  const contents = (level) => [...level.nodes.map(taskNode), ...level.boxes.map(boxNode)];
  const boxNode = (box) => {
    const title = sizes.get(boxElkId(box.id));
    return {
      id: boxElkId(box.id),
      layoutOptions: {
        "elk.padding": BOX_PADDING,
        "elk.nodeSize.constraints": "MINIMUM_SIZE",
        "elk.contentAlignment": "H_CENTER V_TOP",
        "elk.nodeSize.minimum": `(${title ? title.width + 2 * BOX_GAP : 0}, 0)`,
      },
      children: contents(box),
    };
  };
  return {
    id: "root",
    layoutOptions: LAYOUT_OPTIONS,
    children: contents(tree),
    edges: edges.map((e, i) => ({
      id: `e${i}`,
      sources: [portId(e.from, "eo")],
      targets: [portId(e.to, e.kind === "blocks" ? "w" : "ei")],
    })),
  };
}

export const boxElkId = (id) => `box:${id}`;

// layoutSignature is a string that is equal for two layouts when ELK would
// give the same result: the same chips of the same size, the same arrows,
// the same boxes around them.
export function layoutSignature(nodes, edges, sizes, tree = { nodes, boxes: [] }) {
  const parts = nodes.map(({ task }) => {
    const { width, height } = sizes.get(task.id);
    return `${task.id}:${width}x${height}`;
  });
  const flat = `${parts.join(",")}|${edges.map((e) => `${e.from}>${e.to}:${e.kind}`).join(",")}`;
  if (!tree.boxes.length) return flat;
  const titles = [...sizes].filter(([id]) => id.startsWith("box:")).map(([id, { width }]) => `${id}:${width}`);
  return `${flat}|${treeSignature(tree)}|${titles.join(",")}`;
}

// layoutResult reads what ELK returned into {width, height, positions,
// boxes, paths}: positions maps a task id to its chip's {x, y}; boxes lists
// each box of tree as {id, parent, value, x, y, width, height}, outer boxes
// before the boxes in them; paths holds, for each of edges in order, the
// points of its arrow. ELK gives a place relative to the parent. It moves an
// arrow to the lowest box that holds both its ends and gives the points
// relative to that box, so the points are shifted by the place of that box.
export function layoutResult(result, edges, tree = { nodes: [], boxes: [] }) {
  const positions = new Map();
  const boxes = [];
  const origins = new Map([["root", { x: 0, y: 0 }]]);
  const boxInfo = new Map();
  const index = (level, parent) => {
    for (const box of level.boxes) {
      boxInfo.set(boxElkId(box.id), { id: box.id, parent, value: box.value });
      index(box, box.id);
    }
  };
  index(tree, "");
  const walk = (children, dx, dy) => {
    for (const c of children || []) {
      const info = boxInfo.get(c.id);
      if (!info) {
        positions.set(c.id, { x: dx + c.x, y: dy + c.y });
        continue;
      }
      boxes.push({ ...info, x: dx + c.x, y: dy + c.y, width: c.width, height: c.height });
      origins.set(c.id, { x: dx + c.x, y: dy + c.y });
      walk(c.children, dx + c.x, dy + c.y);
    }
  };
  walk(result.children, 0, 0);
  const paths = (result.edges || []).map((e) => {
    const origin = origins.get(e.container) || origins.get("root");
    const points = [];
    for (const s of e.sections || []) {
      points.push(s.startPoint, ...(s.bendPoints || []), s.endPoint);
    }
    return points.map((p) => ({ x: p.x + origin.x, y: p.y + origin.y }));
  });
  return { width: result.width, height: result.height, positions, boxes, paths: edges.map((_, i) => paths[i] || []) };
}

// pathData returns the "d" attribute of an arrow through points.
export function pathData(points) {
  return points.map((p, i) => `${i ? "L" : "M"}${p.x},${p.y}`).join(" ");
}

// readingOrder returns the ids of positions left to right, then top to
// bottom: the order the arrow keys walk the selection.
export function readingOrder(positions) {
  return [...positions.entries()]
    .sort(([, a], [, b]) => a.x - b.x || a.y - b.y)
    .map(([id]) => id);
}
