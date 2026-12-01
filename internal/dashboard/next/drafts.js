// The text that the human typed in a box and did not send. Nothing here touches
// the page.

import { createStore } from "./store.js";

const KEY = "acs.next.drafts";

// draftKey names the text of one box: that of a task's move, or with no move
// that of the task's note.
export const draftKey = (task, move) => (move ? `move:${task}:${move}` : `note:${task}`);

// createDrafts keeps the text of each box in storage, by the rules of
// [createStore].
export function createDrafts(storage) {
  const store = createStore(storage, KEY);
  const set = (key, text) => {
    const drafts = store.read();
    if (text) drafts[key] = text;
    else delete drafts[key];
    store.write(drafts);
  };
  return {
    get: (key) => store.read()[key] || "",
    set,
    // drop forgets the text of key if it is still the text that was sent.
    drop: (key, sent) => {
      if (store.read()[key] === sent) set(key, "");
    },
  };
}
