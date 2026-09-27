// tab_title.js is the dashboard's own tab-title rule (ACS-110): the
// project's name alone, or the name with the count of items that need the
// human when that count is not zero. A project's own emoji (ACS-126)
// shows on the favicon instead, not here, so the two never say the same
// thing twice (ACS-133). It touches no DOM, so it runs under node too
// (see ../tab_title_test.mjs), the same way notify_toggle.js and
// selection.js do (ACS-99, ACS-100).

// dashboardTitle returns the tab title for a project named name with count
// items needing the human: name alone at zero, "name count" otherwise.
export function dashboardTitle(name, count) {
  return count > 0 ? `${name} ${count}` : name;
}
