// How the list is arranged: the order of its rows and the groups they sit in.
// Nothing here touches the page.

// The properties that can group the list and the orders, as [value, label].
export const GROUPS = ["none", "stage", "status", "owner", "type", "workflow", "initiative"].map((g) => [g, g]);
export const ORDERS = [
  ["priority", "priority"],
  ["changed", "last change"],
  ["number", "number"],
];

const numberOf = (task) => Number(/\d+$/.exec(task.id)?.[0] ?? 0);
const byNumber = (a, b) => numberOf(a) - numberOf(b);

const COMPARE = {
  priority: (a, b) => (a.priority ?? Infinity) - (b.priority ?? Infinity),
  changed: (a, b) => (Date.parse(b.since) || 0) - (Date.parse(a.since) || 0),
  number: (a, b) => byNumber(b, a),
};

const isOneOf = (choices, value) => choices.some(([v]) => v === value);

// arrangementOf returns the arrangement that value holds, with the default for
// each part that it does not hold: no group, the order by priority and no
// folded group.
export function arrangementOf(value) {
  const { group, order, folded } = value ?? {};
  return {
    group: isOneOf(GROUPS, group) ? group : "none",
    order: isOneOf(ORDERS, order) ? order : "priority",
    folded: Array.isArray(folded) ? folded.filter((f) => typeof f === "string") : [],
  };
}

// foldKey names the group of value under the property group, as folded holds it.
export const foldKey = (group, value) => `${group}:${value}`;

// listItems returns what the list holds, top to bottom: { task, hidden } for
// each task, and { value, label, count, folded } for the header of each group.
// view is what columnView returns for tasks. A group takes its place and its
// label from the block of its property. It counts the tasks that the filters
// keep, and has no header when they keep none. A hidden task is one that the
// filters leave out or whose group is folded.
export function listItems(tasks, { shown, values, blocks }, { group, order, folded }) {
  const sorted = [...tasks].sort((a, b) => COMPARE[order](a, b) || byNumber(a, b));
  const block = blocks.find((b) => b.facet === group);
  if (!block) return sorted.map((task) => ({ task, hidden: !shown.has(task.id) }));

  const groups = new Map(block.values.map(({ value, label }) => [value, { value, label, tasks: [] }]));
  // A task whose value the block does not list, because other filters hide each
  // task with it, goes after the groups, hidden.
  const unlisted = [];
  // A task that the filters leave out stays in its group, so it keeps its place.
  for (const task of sorted) {
    const found = groups.get(values.get(task.id).get(group)[0]);
    if (found) found.tasks.push(task);
    else unlisted.push(task);
  }
  const items = [];
  for (const { value, label, tasks: members } of groups.values()) {
    const count = members.filter((task) => shown.has(task.id)).length;
    const closed = folded.includes(foldKey(group, value));
    if (count) items.push({ value, label, count, folded: closed });
    for (const task of members) items.push({ task, hidden: closed || !shown.has(task.id) });
  }
  for (const task of unlisted) items.push({ task, hidden: true });
  return items;
}
