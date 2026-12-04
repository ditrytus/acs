// The title of the page, with the count of the tasks that need the human, and
// that count on the icon of the installed app.
import { needsOf } from "./needs.js";

// createBadge returns a function that shows how many of tasks need the human at
// the time now. The title starts with the count and then has name, followed by
// "dashboard". While name is empty, it has the title that the page had at load.
// A browser can have no badge, or can refuse it. Then only the title shows the
// count.
//
// The function sends a count to the badge once. It sends the count again after a
// refused call, and after a change of the display mode: a call from a tab does
// nothing for the app that the page moves into later.
export function createBadge({ navigator, document, matchMedia }) {
  const own = document.title;
  let shown;
  const forget = () => {
    shown = undefined;
  };
  matchMedia?.("(display-mode: standalone)").addEventListener("change", forget);
  return function show(tasks, name, now) {
    const count = tasks.filter((t) => needsOf(t, now).length > 0).length;
    const named = name ? `${name} dashboard` : own;
    const title = count ? `(${count}) ${named}` : named;
    if (document.title !== title) document.title = title;
    if (count === shown) return;
    shown = count;
    const call = count ? navigator.setAppBadge?.(count) : navigator.clearAppBadge?.();
    call?.catch(forget);
  };
}
