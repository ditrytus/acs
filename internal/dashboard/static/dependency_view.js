// dependency_view.js: what the dependency view draws and how it asks ELK to
// lay it out — which tasks are nodes, which dependencies are edges, the graph
// ELK takes and the arrows it returns. It touches no DOM, so it can run, and
// be tested, without a browser (see dependency_view_test.mjs, run through node
// by TestDependencyView). app.js owns the chips, the measuring and the SVG.

import { dependencyPairs, relatedIds } from "./dependency_overlay.js";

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

// dependencyNodes returns the tasks the dependency view draws, each as
// {task, category, muted}, in the order of tasks. matches says which tasks
// pass the label filter. A task that is not final is a node. A final task is
// a node, muted, when showFinished is set, or when a direct dependency or
// dependent of it is a node that is not final. A dropped task never is.
export function dependencyNodes({ tasks, workflows, matches, showFinished }) {
  const info = new Map();
  for (const task of tasks) {
    if (!matches(task)) continue;
    const status = statusOf(workflows, task);
    const final = status ? Boolean(status.final) : false;
    if (final && status.name === DROPPED_STATUS) continue;
    info.set(task.id, { task, category: status ? status.category : task.category, final });
  }
  const open = new Set([...info.values()].filter((n) => !n.final).map((n) => n.task.id));
  const nodes = [];
  for (const node of info.values()) {
    if (!node.final) {
      nodes.push({ ...node, muted: false });
      continue;
    }
    const touches = [...relatedIds(node.task)].some((id) => open.has(id));
    if (showFinished || touches) nodes.push({ ...node, muted: true });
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
  "elk.padding": "[top=16,left=16,bottom=16,right=16]",
  "elk.spacing.nodeNode": "20",
  "elk.layered.spacing.nodeNodeBetweenLayers": "56",
  "elk.layered.spacing.edgeNodeBetweenLayers": "24",
  "elk.layered.spacing.edgeEdgeBetweenLayers": "10",
};

const portId = (id, port) => `${id}~${port}`;

// elkGraph returns the graph that ELK lays out. Each node has three ports on
// fixed sides: west for the arrows that land from a blocker, east-out for
// the arrows that leave, east-in for the arrows that land from an earlier
// task or a base. So a blocker's layer comes before the layer of what it
// blocks, and a later task's right edge is right of the earlier one's.
// sizes maps a task id to the measured {width, height} of its chip.
export function elkGraph(nodes, edges, sizes) {
  return {
    id: "root",
    layoutOptions: LAYOUT_OPTIONS,
    children: nodes.map(({ task }) => {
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
    }),
    edges: edges.map((e, i) => ({
      id: `e${i}`,
      sources: [portId(e.from, "eo")],
      targets: [portId(e.to, e.kind === "blocks" ? "w" : "ei")],
    })),
  };
}

// layoutSignature is a string that is equal for two layouts when ELK would
// give the same result: the same chips of the same size, the same arrows.
export function layoutSignature(nodes, edges, sizes) {
  const parts = nodes.map(({ task }) => {
    const { width, height } = sizes.get(task.id);
    return `${task.id}:${width}x${height}`;
  });
  return `${parts.join(",")}|${edges.map((e) => `${e.from}>${e.to}:${e.kind}`).join(",")}`;
}

// layoutResult reads what ELK returned into {width, height, positions,
// paths}: positions maps a task id to its chip's {x, y}; paths holds, for
// each of edges in order, the points of its arrow.
export function layoutResult(result, edges) {
  const positions = new Map(result.children.map((c) => [c.id, { x: c.x, y: c.y }]));
  const paths = (result.edges || []).map((e) => {
    const points = [];
    for (const s of e.sections || []) {
      points.push(s.startPoint, ...(s.bendPoints || []), s.endPoint);
    }
    return points;
  });
  return { width: result.width, height: result.height, positions, paths: edges.map((_, i) => paths[i] || []) };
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
