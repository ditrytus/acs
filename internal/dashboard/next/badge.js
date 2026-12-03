// The count of the tasks that need the human, on the title of the page and on
// the icon of the installed app.
import { needsOf } from "./needs.js";

// createBadge returns a function that shows how many of tasks need the human at
// the time now. The title starts with the count and then has name, or its own
// first text while name is empty. A browser can have no badge, or refuse it;
// the title then carries the count alone.
export function createBadge({ navigator, document }) {
  const own = document.title;
  let shown;
  return function show(tasks, name, now) {
    const count = tasks.filter((t) => needsOf(t, now).length > 0).length;
    const title = count ? `(${count}) ${name || own}` : name || own;
    if (document.title !== title) document.title = title;
    if (count === shown) return;
    shown = count;
    const call = count ? navigator.setAppBadge?.(count) : navigator.clearAppBadge?.();
    call?.catch(() => {});
  };
}
