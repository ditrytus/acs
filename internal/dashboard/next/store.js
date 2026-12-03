// One JSON value that the browser keeps for the page. Nothing here touches the
// page.

// browserStorage is localStorage, which is not there until a call asks for it.
export const browserStorage = {
  getItem: (key) => localStorage.getItem(key),
  setItem: (key, value) => localStorage.setItem(key, value),
};

// createStore keeps one object under key in storage, which has the getItem and
// setItem of localStorage. A browser can refuse its storage; the object then
// lives as long as the page.
export function createStore(storage, key) {
  let kept = {};
  // Whether the storage refused the last write, so that it holds an older value.
  let behind = false;
  return {
    // read asks the storage each time, because another window of the dashboard
    // writes the same item. After a write that the storage refused, it holds an
    // older value, and read does not ask it.
    read() {
      if (behind) return kept;
      try {
        kept = JSON.parse(storage.getItem(key)) || {};
      } catch {
        // What this page has stays.
      }
      return kept;
    },
    write(value) {
      kept = value;
      try {
        storage.setItem(key, JSON.stringify(kept));
        behind = false;
      } catch {
        behind = true;
      }
    },
  };
}
