// tab_title.js is the dashboard's own tab-title rule (ACS-110, ACS-126):
// the project's own emoji, when it has one, before its name, with the
// count of items that need the human appended when that count is not
// zero. It touches no DOM, so it runs under node too (see
// ../tab_title_test.mjs), the same way notify_toggle.js and selection.js
// do (ACS-99, ACS-100).

// dashboardTitle returns the tab title for a project named name, with
// project-own emoji (empty for a project with none) and count items
// needing the human: "emoji name", plus " count" once count is not zero.
export function dashboardTitle(name, count, emoji) {
  const base = emoji ? `${emoji} ${name}` : name;
  return count > 0 ? `${base} ${count}` : base;
}
