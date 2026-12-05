// What the list shows while it is held: the rows and the order of its last
// drawing, with each row as it is now. Nothing here touches the page.

const keyOf = (item) => (item.task ? item.task.id : `group:${item.value}`);

// seen returns the headers and the rows of items that the screen shows, top to
// bottom, each as [key, place]. The place of a row names its group and its
// level in a tree.
function seen(items) {
  let group = "";
  const list = [];
  for (const item of items) {
    if (!item.task) group = item.value;
    if (!item.hidden) list.push([keyOf(item), item.task ? `${group}/${item.task.id}/${item.depth || 0}` : keyOf(item)]);
  }
  return list;
}

const headers = (items) => JSON.stringify(items.filter((i) => !i.task).map(keyOf).sort());

// wordsOf says how fresh differs from a list of the items of held, or "" when
// both show the same rows in the same places.
function wordsOf(held, fresh) {
  const [before, now] = [seen(held), seen(fresh)];
  const rows = (list) => new Set(list.map(([key]) => key));
  const [shown, wanted] = [rows(before), rows(now)];
  const added = fresh.filter((i) => i.task && !i.hidden && !shown.has(i.task.id)).length;
  const left = held.filter((i) => i.task && !i.hidden && !wanted.has(i.task.id)).length;
  const places = (list, other) => JSON.stringify(list.filter(([key]) => other.has(key)).map(([, place]) => place));
  const words = [added && `${added} new`, left && `${left} left`].filter(Boolean);
  // A header that comes or goes, with no new row or left row, is a new order.
  const reordered = places(before, wanted) !== places(now, shown) || (!words.length && headers(held) !== headers(fresh));
  if (reordered) words.push("new order");
  return words.join(" · ");
}

// keep returns the items of held, each as fresh has it. A row keeps its level
// in a tree, and has left when fresh no longer shows it. A header with no row
// in fresh counts no row and no need.
function keep(held, fresh) {
  const now = new Map(fresh.map((item) => [keyOf(item), item]));
  return held.map((item) => {
    const next = now.get(keyOf(item));
    if (!item.task) return next ?? { ...item, count: 0, needs: 0 };
    const row = next ?? item;
    return { ...row, depth: item.depth, hidden: item.hidden, left: !item.hidden && (!next || next.hidden) };
  });
}

// createHold keeps the items of the last drawing of the list, which are those
// of listItems.
export function createHold() {
  let drawn = null;
  return {
    // show returns the items to draw for the fresh ones, and the words about
    // what is held. A row of a held list that is no longer shown has left:
    // true.
    show(fresh, held) {
      const words = held && drawn ? wordsOf(drawn, fresh) : "";
      drawn = words ? keep(drawn, fresh) : fresh;
      return { items: drawn, words };
    },
    // release makes the next drawing show what is fresh.
    release() {
      drawn = null;
    },
  };
}
