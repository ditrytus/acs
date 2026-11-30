// What the detail keeps in the address and in the browser. Nothing here touches
// the page.

const KEY = "acs.next.detail";

// readAddress returns the task that the fragment of the address names, and its
// tab. With no task, both are "".
export function readAddress(hash) {
  const query = new URLSearchParams(hash.replace(/^#/, ""));
  const task = query.get("task") || "";
  return { task, tab: (task && query.get("tab")) || "" };
}

// writeAddress returns the fragment that names task and its tab.
export const writeAddress = ({ task, tab }) => (task ? `#${new URLSearchParams({ task, tab })}` : "");

// createMemory keeps, in storage with the getItem and setItem of localStorage,
// the width that the human chose for the detail and the tasks whose text for
// agents the human opened. A browser can refuse its storage; the choices then
// live as long as the page.
export function createMemory(storage) {
  let kept = {};
  // Read each time: another window of the dashboard writes the same item.
  const read = () => {
    try {
      kept = JSON.parse(storage.getItem(KEY)) || {};
    } catch {
      // The choices of this page stay.
    }
    return kept;
  };
  const write = (changes) => {
    kept = { ...read(), ...changes };
    try {
      storage.setItem(KEY, JSON.stringify(kept));
    } catch {
      // The choices of this page stay.
    }
  };
  const opened = () => {
    const { agents } = read();
    return Array.isArray(agents) ? agents : [];
  };
  return {
    // width returns the chosen width in pixels, or 0 for the default.
    width: () => Number(read().width) || 0,
    setWidth: (width) => write({ width }),
    agentsOpen: (task) => opened().includes(task),
    setAgentsOpen: (task, open) => {
      const others = opened().filter((id) => id !== task);
      write({ agents: open ? [...others, task] : others });
    },
  };
}
