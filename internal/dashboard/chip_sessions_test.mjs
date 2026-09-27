// chip_sessions_test.mjs checks [chipSessionLines] (static/chip_sessions.js),
// a chip's own one-line-per-session layout (ACS-125). It touches no DOM, so
// it runs directly under node — see TestChipSessionLines, which shells out
// to it.

import assert from "node:assert/strict";
import { chipSessionLines } from "./static/chip_sessions.js";

// one session: one line, its own agent and state, no focus control — this
// session cannot be focused (no backend ref recorded).
assert.deepEqual(chipSessionLines([{ agent: "developer", state: "started" }]), [
  { agent: "developer", state: "started", showFocus: false },
]);

// two sessions, of different agents: one line each, in the given order.
assert.deepEqual(
  chipSessionLines([
    { agent: "developer", state: "started", can_focus: true, ref: "workspace:12" },
    { agent: "reviewer", state: "waiting" },
  ]),
  [
    { agent: "developer", state: "started", showFocus: true },
    { agent: "reviewer", state: "waiting", showFocus: false },
  ],
);

// a session that cannot be focused has no control: can_focus false, even
// with a ref recorded.
assert.equal(
  chipSessionLines([{ agent: "developer", state: "started", can_focus: false, ref: "workspace:12" }])[0].showFocus,
  false,
);

// a session with can_focus and a ref, but ended, is no longer live: still
// no control.
assert.equal(
  chipSessionLines([{ agent: "developer", state: "ended", can_focus: true, ref: "workspace:12" }])[0].showFocus,
  false,
);

// no sessions at all: no lines, not a crash.
assert.deepEqual(chipSessionLines([]), []);
assert.deepEqual(chipSessionLines(undefined), []);

console.log("ok");
