// How the list is arranged: the order of its rows and the groups they sit in.
// Nothing here touches the page.
import { dependencyOrder, openBlockers, waitingChip, waitsChip } from "./relations.js";

// The properties that can group the list and the orders, as [value, label].
export const GROUPS = ["none", "stage", "status", "owner", "type", "workflow", "initiative"].map((g) => [g, g]);
export const ORDERS = [
  ["dependencies", "dependencies"],
  ["priority", "priority"],
  ["changed", "last change"],
  ["number", "number"],
];

// The two ways to show the relations in the order by dependencies.
export const RELATIONS = ["tree", "marks"];

// numberOf returns the number at the end of the ID of task, else 0.
export const numberOf = (task) => Number(/\d+$/.exec(task.id)?.[0] ?? 0);
// byNumber orders two tasks by the numbers of their IDs.
export const byNumber = (a, b) => numberOf(a) - numberOf(b);

const byPriority = (a, b) => (a.priority ?? Infinity) - (b.priority ?? Infinity);

const COMPARE = {
  // The order that decides between tasks which do not wait for each other.
  dependencies: byPriority,
  priority: byPriority,
  changed: (a, b) => (Date.parse(b.since) || 0) - (Date.parse(a.since) || 0),
  number: (a, b) => byNumber(b, a),
};

const isOneOf = (choices, value) => choices.some(([v]) => v === value);

// arrangementOf returns the arrangement that value holds, with the default for
// each part that it does not hold: no group, the order by priority, the tree
// and no folded group.
export function arrangementOf(value) {
  const { group, order, relationsAs, folded } = value ?? {};
  return {
    group: isOneOf(GROUPS, group) ? group : "none",
    order: isOneOf(ORDERS, order) ? order : "priority",
    relationsAs: RELATIONS.includes(relationsAs) ? relationsAs : "tree",
    folded: Array.isArray(folded) ? folded.filter((f) => typeof f === "string") : [],
  };
}

// foldKey names the group of value under the property group, as folded holds it.
export const foldKey = (group, value) => `${group}:${value}`;

// rowsOf returns the function that turns tasks, sorted by the order, into
// items: { task, hidden } each, and in the order by dependencies also the depth,
// the chips and highlightIds. Folds are applied after it.
function rowsOf(tasks, shown, { order, relationsAs }) {
  if (order !== "dependencies") return (list) => list.map((task) => ({ task, hidden: !shown.has(task.id) }));
  const tree = relationsAs === "tree";
  const blockers = openBlockers(tasks);
  const byID = new Map(tasks.map((task) => [task.id, task]));
  const waiting = new Map();
  for (const id of [...blockers.values()].flat()) waiting.set(id, (waiting.get(id) ?? 0) + 1);
  return (list) => {
    const arranged = dependencyOrder(list.map((task) => task.id), {
      shown,
      blockers,
      tree,
      byIdNumber: (a, b) => byNumber(byID.get(a), byID.get(b)),
    });
    const place = new Map(arranged.map(({ id }, at) => [id, at]));
    const placeOf = (id) => place.get(id) ?? arranged.length;
    return arranged.map(({ id, depth, parent }) => {
      const others = blockers
        .get(id)
        .filter((blocker) => blocker !== parent)
        .map((blocker) => byID.get(blocker))
        .sort((a, b) => placeOf(a.id) - placeOf(b.id) || byNumber(a, b));
      return {
        task: byID.get(id),
        hidden: !shown.has(id),
        depth,
        waitsFor: waitsChip(others.map(numberOf)),
        waiting: tree ? null : waitingChip(waiting.get(id)),
        // The pointer highlights relations in the marks only.
        highlightIds: tree ? null : blockers.get(id).join(" ") || null,
      };
    });
  };
}

// listItems returns what the list holds, top to bottom: an item of rowsOf for
// each task, and { value, label, count, needs, folded } for the header of each
// group. view is what columnView returns for tasks. A group takes its place and its
// label from the block of its property. It counts the tasks that the filters
// keep, and has no header when they keep none; its tasks keep their place,
// hidden. needs is how many of the counted tasks the block "Needs you" does not
// count as "nothing". A hidden task is one that the filters leave out or whose
// group is folded. The block of the property lists the value of every task. When
// first is given, the task with that ID comes before every other task, and its
// group before every other group.
export function listItems(tasks, { shown, values, blocks }, arrangement, first) {
  const { group, order, folded } = arrangement;
  const arranged = rowsOf(tasks, shown, arrangement);
  const isFirst = (task) => task.id === first;
  // The first task is arranged alone, so that no order by dependencies puts a
  // task that it waits for above it.
  const rows = (list) => (list.length && isFirst(list[0]) ? [...arranged([list[0]]), ...arranged(list.slice(1))] : arranged(list));
  const sorted = [...tasks].sort((a, b) => isFirst(b) - isFirst(a) || COMPARE[order](a, b) || byNumber(a, b));
  const block = blocks.find((b) => b.facet === group);
  if (!block) return rows(sorted);

  const groups = new Map(block.values.map(({ value, label }) => [value, { value, label, tasks: [] }]));
  // A task that the filters leave out stays in its group, so it keeps its place.
  for (const task of sorted) groups.get(values.get(task.id).get(group)[0]).tasks.push(task);
  const items = [];
  const placed = [...groups.values()].sort((a, b) => b.tasks.some(isFirst) - a.tasks.some(isFirst));
  for (const { value, label, tasks: members } of placed) {
    const counted = members.filter((task) => shown.has(task.id));
    const count = counted.length;
    const closed = folded.includes(foldKey(group, value));
    if (count) items.push({ value, label, count, needs: counted.filter((task) => values.get(task.id).get("needs")[0] !== "nothing").length, folded: closed });
    for (const item of rows(members)) items.push(closed ? { ...item, hidden: true } : item);
  }
  return items;
}
