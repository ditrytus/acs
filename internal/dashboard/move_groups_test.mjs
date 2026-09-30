// move_groups_test.mjs checks static/move_groups.js: the grouping of a
// task's moves by target status, and the .move-group elements built from
// it (ACS-144). A minimal fake document stands in for the DOM — see
// TestMoveGroups, which shells out to this file.

import assert from "node:assert/strict";
import { groupMovesByTarget, buildMoveGroups } from "./static/move_groups.js";

class El {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.className = "";
    this.textContent = "";
  }
  appendChild(c) {
    this.children.push(c);
    return c;
  }
}
const doc = { createElement: (t) => new El(t) };

const statuses = [
  { name: "in-progress", owner_kind: "agent" },
  { name: "review", owner_kind: "human" },
  { name: "accepted", owner_kind: "none" },
];
// listed out of workflow order on purpose
const moves = [
  { name: "accept", to: "accepted" },
  { name: "request-changes", to: "in-progress" },
  { name: "override", to: "accepted" },
];

assert.deepEqual(
  groupMovesByTarget(moves, statuses.map((s) => s.name)).map((g) => [g.status, g.moves.map((m) => m.name)]),
  [
    ["in-progress", ["request-changes"]],
    ["accepted", ["accept", "override"]],
  ],
);

const button = (m) => {
  const b = new El("button");
  b.textContent = m.name;
  return b;
};
const groups = buildMoveGroups(doc, moves, statuses, button);
assert.equal(groups.length, 2, "two target statuses make two groups");
assert.ok(groups.every((g) => g.className.split(" ").includes("move-group")));
assert.deepEqual(groups.map((g) => g.children[0].textContent), ["in-progress", "accepted"]);
assert.ok(groups.every((g) => g.children[0].className === "move-group-head"));
assert.ok(groups[0].className.includes("owner-agent"));
assert.deepEqual(groups[0].children.slice(1).map((b) => b.textContent), ["request-changes"]);
assert.deepEqual(groups[1].children.slice(1).map((b) => b.textContent), ["accept", "override"]);

// a group of one move still has its heading
assert.equal(buildMoveGroups(doc, [moves[1]], statuses, button)[0].children[0].textContent, "in-progress");
// a target the workflow does not list goes last
assert.deepEqual(groupMovesByTarget([{ to: "zz" }, { to: "review" }], ["review"]).map((g) => g.status), ["review", "zz"]);
