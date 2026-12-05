// next_held_test.mjs checks what the new page draws while its list is held
// (next/held.js): the rows and their order stay, and the words of the pill name
// what is held. See TestNextHeld, which shells out to it.
import assert from "node:assert/strict";
import { createHold } from "./next/held.js";

const row = (id, more) => ({ task: { id, title: id }, hidden: false, ...more });
const header = (value, count = 1) => ({ value, label: value, count, folded: false });

// lines writes items as one line: "-" is a hidden row and "~" a dimmed one.
const lines = (items) =>
  items.map((i) => (i.task ? `${i.hidden ? "-" : ""}${i.left ? "~" : ""}${i.task.id}` : `${i.label} ${i.count}:`)).join(" ");

// after holds the list as before, then returns what it shows for fresh.
function after(before, fresh) {
  const hold = createHold();
  hold.show(before, false);
  const { items, words } = hold.show(fresh, true);
  return [lines(items), words];
}

const two = [row("T-1"), row("T-2")];

assert.deepEqual(after(two, two), ["T-1 T-2", ""]);
assert.deepEqual(after(two, [row("T-2"), row("T-1")]), ["T-1 T-2", "new order"]);
assert.deepEqual(after(two, [row("T-3"), ...two]), ["T-1 T-2", "1 new"]);
assert.deepEqual(after(two, [row("T-2")]), ["~T-1 T-2", "1 left"]);
assert.deepEqual(after(two, [row("T-1", { hidden: true }), row("T-2")]), ["~T-1 T-2", "1 left"]);
assert.deepEqual(after(two, [row("T-4"), row("T-3"), row("T-2")]), ["~T-1 T-2", "2 new · 1 left"]);
assert.deepEqual(after(two, [row("T-3"), row("T-2"), row("T-1")]), ["T-1 T-2", "1 new · new order"]);

// A row that the filters hid is new when they keep it, and stays hidden.
assert.deepEqual(after([row("T-1"), row("T-2", { hidden: true })], two), ["T-1 -T-2", "1 new"]);

// A task that changes its group keeps its place.
const grouped = [header("a", 2), row("T-1"), row("T-2"), header("b"), row("T-3")];
assert.deepEqual(
  after(grouped, [header("a"), row("T-1"), header("b", 2), row("T-2"), row("T-3")]),
  ["a 1: T-1 T-2 b 2: T-3", "new order"],
);
// A header whose rows left stays with them, with no row to count.
assert.deepEqual(after(grouped, [header("a", 2), row("T-1"), row("T-2")]), ["a 2: T-1 T-2 b 0: ~T-3", "1 left"]);
// The only row of a group moves to a group of its own: no row changes its
// place among the rows, and the header still waits.
assert.deepEqual(after([header("a"), row("T-1")], [header("c"), row("T-1")]), ["a 0: T-1", "new order"]);

// A row changes in place: the list shows the task as it is now.
const hold = createHold();
hold.show(two, false);
const renamed = { task: { id: "T-1", title: "renamed" }, hidden: false };
assert.equal(hold.show([renamed, row("T-2")], true).items[0].task.title, "renamed");

// A task that is gone keeps what the list last showed of it.
assert.equal(hold.show([row("T-2")], true).items[0].task.title, "renamed");

// A list that is not held, or was released, shows what is fresh.
assert.deepEqual(hold.show([row("T-2")], false), { items: [row("T-2")], words: "" });
hold.show(two, false);
hold.release();
assert.equal(lines(hold.show([row("T-2")], true).items), "T-2");

// A held list with no drawing yet has nothing to keep.
assert.equal(lines(createHold().show(two, true).items), "T-1 T-2");

// In a held list a row keeps its level in the tree, and a new level is a new
// order. Its chips are as they are now.
const tree = createHold();
tree.show([row("T-1", { depth: 0 }), row("T-2", { depth: 1, waitsFor: "waits for 1" })], false);
const flat = tree.show([row("T-1", { depth: 0 }), row("T-2", { depth: 0, waitsFor: undefined })], true);
assert.equal(flat.words, "new order");
assert.equal(flat.items[1].depth, 1);
assert.equal(flat.items[1].waitsFor, undefined);
// A gone row keeps its chips with the rest of what the list showed of it.
tree.release();
tree.show([row("T-1", { waiting: "1 waits for it" })], false);
assert.equal(tree.show([], true).items[0].waiting, "1 waits for it");

// A held header whose rows all went says nothing about needs.
const needing = createHold();
needing.show([{ ...header("new"), needs: 1 }, row("T-1")], false);
const [emptied] = needing.show([], true).items;
assert.deepEqual([emptied.count, emptied.needs], [0, 0]);
