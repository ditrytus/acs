// The text that the human typed in a box and did not send. Nothing here touches
// the page.

const KEY = "acs.next.drafts";

// draftKey names the text of one box: that of a task's move, or with no move
// that of the task's note.
export const draftKey = (task, move) => (move ? `move:${task}:${move}` : `note:${task}`);

// createDrafts keeps the text of each box in storage, which has the getItem and
// setItem of localStorage. A browser can refuse its storage; the text then lives
// as long as the page.
export function createDrafts(storage) {
  let drafts = {};
  // Read each time: another window of the dashboard writes the same item.
  const read = () => {
    try {
      drafts = JSON.parse(storage.getItem(KEY)) || {};
    } catch {
      // The drafts of this page stay.
    }
    return drafts;
  };
  const write = () => {
    try {
      storage.setItem(KEY, JSON.stringify(drafts));
    } catch {
      // The drafts of this page stay.
    }
  };
  const set = (key, text) => {
    read();
    if (text) drafts[key] = text;
    else delete drafts[key];
    write();
  };
  return {
    get: (key) => read()[key] || "",
    set,
    // drop forgets the text of key if it is still the text that was sent.
    drop: (key, sent) => {
      if (read()[key] === sent) set(key, "");
    },
  };
}
