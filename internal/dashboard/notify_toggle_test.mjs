// notify_toggle_test.mjs checks [notifyToggleView] (static/notify_toggle.js),
// the notify toggle's own pure decision from (stored choice, permission,
// broken) alone (ACS-100). It has no DOM, no localStorage and no
// Notification global to set up, so it runs directly under node — see
// TestNotifyToggleView, which shells out to it.

import assert from "node:assert/strict";
import { notifyToggleView } from "./static/notify_toggle.js";

const cases = [
  // never asked, whatever the browser has granted: off.
  { wanted: false, permission: "default", broken: false, want: "off" },
  { wanted: false, permission: "granted", broken: false, want: "off" },

  // asked, but the browser has not (yet, or no longer) granted it: off, not on.
  { wanted: true, permission: "default", broken: false, want: "off" },

  // asked and granted: on. Reloading the page must land here again, from
  // the same two stored facts, with no extra click.
  { wanted: true, permission: "granted", broken: false, want: "on" },

  // asked, granted, but the toggle's own test notification came back
  // broken: on, but the browser showed nothing.
  { wanted: true, permission: "granted", broken: true, want: "broken" },

  // denied always wins, whatever wanted or broken say.
  { wanted: true, permission: "denied", broken: false, want: "denied" },
  { wanted: true, permission: "denied", broken: true, want: "denied" },
  { wanted: false, permission: "denied", broken: false, want: "denied" },
];

for (const c of cases) {
  const got = notifyToggleView(c.wanted, c.permission, c.broken);
  assert.equal(
    got.state,
    c.want,
    `notifyToggleView(${c.wanted}, ${JSON.stringify(c.permission)}, ${c.broken}).state = ${JSON.stringify(got.state)}, want ${JSON.stringify(c.want)}`,
  );
}

// The "broken" and "denied" states carry a title naming the likely cause;
// "on" and "off" carry none.
assert.equal(notifyToggleView(true, "granted", true).title !== "", true, "broken must carry a title");
assert.equal(notifyToggleView(true, "denied", false).title !== "", true, "denied must carry a title");
assert.equal(notifyToggleView(true, "granted", false).title, "", "on must carry no title");
assert.equal(notifyToggleView(false, "granted", false).title, "", "off must carry no title");

console.log("ok");
