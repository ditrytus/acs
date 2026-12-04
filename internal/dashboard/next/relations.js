// What waits for what: the open relations between tasks, the order and the
// levels that they give a list, and the words of their chips. Nothing here
// touches the page.

// openBlockers returns, for each task, the IDs of the tasks that it waits for
// and that are not over. A task that is over waits for nothing, and a blocker
// that the list does not have counts as over.
export function openBlockers(tasks) {
  const open = new Set(tasks.filter((t) => t.category !== "done").map((t) => t.id));
  return new Map(
    tasks.map((t) => [t.id, open.has(t.id) ? [...new Set(t.blocked_by)].filter((id) => id !== t.id && open.has(id)) : []]),
  );
}

// parentsOf returns, for each ID of ids, the shown tasks of ids that it waits
// for. A blocker that is not shown, or that ids does not hold, is replaced by
// the tasks that it waits for, by the same rule.
function parentsOf(ids, shown, blockers) {
  const listed = new Set(ids);
  return new Map(
    ids.map((id) => {
      const found = new Set();
      const seen = new Set([id]);
      const walk = (from) => {
        for (const blocker of blockers.get(from)) {
          if (seen.has(blocker)) continue;
          seen.add(blocker);
          if (listed.has(blocker) && shown.has(blocker)) found.add(blocker);
          else walk(blocker);
        }
      };
      walk(id);
      return [id, [...found]];
    }),
  );
}

// componentsOf returns the strongly connected components of the graph: each
// cycle as one list of IDs, and each other ID alone.
function componentsOf(ids, parents) {
  const index = new Map();
  const low = new Map();
  const stack = [];
  const stacked = new Set();
  const found = [];
  const visit = (id) => {
    index.set(id, index.size);
    low.set(id, index.get(id));
    stack.push(id);
    stacked.add(id);
    for (const parent of parents.get(id)) {
      if (!index.has(parent)) {
        visit(parent);
        low.set(id, Math.min(low.get(id), low.get(parent)));
      } else if (stacked.has(parent)) {
        low.set(id, Math.min(low.get(id), index.get(parent)));
      }
    }
    if (low.get(id) !== index.get(id)) return;
    const members = stack.splice(stack.indexOf(id));
    for (const member of members) stacked.delete(member);
    found.push(members);
  };
  for (const id of ids) if (!index.has(id)) visit(id);
  return found;
}

// dependencyOrder returns ids so that each comes after every task that it waits
// for, as { id, depth, parent }. ids come in the order that decides between
// tasks which do not wait for each other. The tasks of a cycle stay together,
// by byIdNumber. As a tree, a task follows the last of the tasks that it waits
// for, one level below it. parent is the last task of the level above when the
// task waits for that one, and else undefined. When not a tree, each depth is 0
// and each parent is undefined.
export function dependencyOrder(ids, { shown, blockers, tree, byIdNumber }) {
  const parents = parentsOf(ids, shown, blockers);
  const rank = new Map(ids.map((id, at) => [id, at]));
  const nodes = componentsOf(ids, parents).map((members) => ({
    members: members.sort(byIdNumber),
    rank: Math.min(...members.map((id) => rank.get(id))),
    waits: 0,
    next: [],
  }));
  const nodeOf = new Map(nodes.flatMap((node) => node.members.map((id) => [id, node])));
  for (const node of nodes) {
    const before = new Set(node.members.flatMap((id) => parents.get(id).map((parent) => nodeOf.get(parent))));
    before.delete(node);
    node.waits = before.size;
    for (const other of before) other.next.push(node);
  }

  const byRank = (a, b) => a.rank - b.rank;
  const order = [];
  const emit = (node, depth, above) => {
    for (const id of node.members) order.push({ id, depth, parent: parents.get(id).includes(above) ? above : undefined });
  };
  // A node is free once the last node that it waits for is in the order.
  const free = (node) => --node.waits === 0;
  const roots = nodes.filter((node) => !node.waits).sort(byRank);
  if (tree) {
    const walk = (node, depth, above) => {
      emit(node, depth, above);
      for (const next of node.next.sort(byRank)) if (free(next)) walk(next, depth + 1, node.members.at(-1));
    };
    for (const root of roots) walk(root, 0);
  } else {
    const ready = roots;
    while (ready.length) {
      const node = ready.shift();
      emit(node, 0);
      ready.push(...node.next.filter(free));
      ready.sort(byRank);
    }
  }
  return order;
}

// waitsChip names the first of numbers, in the order given, and how many more
// there are. It returns null for none.
export const waitsChip = (numbers) =>
  numbers.length ? `waits for ${numbers[0]}${numbers.length > 1 ? ` +${numbers.length - 1}` : ""}` : null;

// waitingChip says how many tasks wait for a task. It returns null for none.
export const waitingChip = (count) => (count ? `${count} ${count === 1 ? "waits" : "wait"} for it` : null);
