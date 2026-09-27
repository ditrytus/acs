// tab_title_test.mjs checks [dashboardTitle] (static/tab_title.js), the
// tab-title rule's own pure decision from (project name, count) alone
// (ACS-110). It has no DOM to set up, so it runs directly under node —
// see TestDashboardTitle, which shells out to it.

import assert from "node:assert/strict";
import { dashboardTitle } from "./static/tab_title.js";

const cases = [
  // zero: the project's name alone, so the number means something when
  // it shows.
  { name: "acs", count: 0, want: "acs" },

  // otherwise: the name, then the count.
  { name: "acs", count: 3, want: "acs 3" },
  { name: "acs", count: 1, want: "acs 1" },
];

for (const c of cases) {
  const got = dashboardTitle(c.name, c.count);
  assert.equal(
    got,
    c.want,
    `dashboardTitle(${JSON.stringify(c.name)}, ${c.count}) = ${JSON.stringify(got)}, want ${JSON.stringify(c.want)}`,
  );
}

console.log("ok");
