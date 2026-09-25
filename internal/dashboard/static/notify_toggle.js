// notify_toggle.js is the header's notify control, decided from three facts
// alone: whether the human asked for notifications, what the browser's own
// Notification.permission says, and whether the toggle's own test
// notification came back broken. It touches no DOM, no localStorage and no
// Notification global, so it runs the same under a browser and under Node
// (see ../notify_toggle_test.mjs) — the only way to check the toggle's own
// logic without a real browser (ACS-100).

// notifyToggleView returns the control's data-state, its text and its
// title tooltip. A denied permission always wins, whatever wanted or broken
// say; the wanted choice needs a granted permission before "on" applies at
// all; and broken only shows once the toggle is genuinely on.
export function notifyToggleView(wanted, permission, broken) {
  if (permission === "denied") {
    return {
      state: "denied",
      text: "notifications: blocked",
      title: "the browser has blocked notifications for this page",
    };
  }
  if (wanted && permission === "granted") {
    if (broken) {
      return {
        state: "broken",
        text: "notifications: on, but the browser showed nothing",
        title: "check the system's notification setting for this browser",
      };
    }
    return { state: "on", text: "notifications: on", title: "" };
  }
  return { state: "off", text: "notifications: off", title: "" };
}
