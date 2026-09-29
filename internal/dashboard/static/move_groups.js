// move_groups.js: the grouping of a task's moves by the status they lead
// to. It touches no DOM, so it runs, and is tested, without a browser (see
// ../move_groups_test.mjs, run through node by TestMoveGroups).

// groupMovesByTarget groups moves by their own `to`, one group per target
// status, in the order of statusNames (the workflow's statuses, in profile
// order). A target the workflow does not list goes after the listed ones,
// in first-seen order. Inside a group the moves keep their given order.
export function groupMovesByTarget(moves, statusNames) {
  const order = new Map((statusNames || []).map((n, i) => [n, i]));
  const groups = new Map();
  for (const m of moves || []) {
    if (!groups.has(m.to)) groups.set(m.to, { status: m.to, moves: [] });
    groups.get(m.to).moves.push(m);
  }
  const rank = (g) => (order.has(g.status) ? order.get(g.status) : order.size);
  return [...groups.values()].sort((a, b) => rank(a) - rank(b));
}

// buildMoveGroups makes one .move-group element per target status of moves,
// in the workflow's status order (statuses: {name, owner_kind}, in profile
// order). Each carries a .move-group-head with the status name, coloured
// like the status box (owner-<kind>), and the nodes that renderMove(move)
// returns for its moves.
export function buildMoveGroups(doc, moves, statuses, renderMove) {
  const kinds = new Map((statuses || []).map((s) => [s.name, s.owner_kind]));
  return groupMovesByTarget(
    moves,
    (statuses || []).map((s) => s.name),
  ).map((g) => {
    const el = doc.createElement("div");
    el.className = `move-group owner-${kinds.get(g.status) || "none"}`;
    el.dataset.status = g.status;
    const head = doc.createElement("div");
    head.className = "move-group-head";
    head.textContent = g.status;
    el.appendChild(head);
    for (const m of g.moves) el.appendChild(renderMove(m));
    return el;
  });
}
