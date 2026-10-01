// chip_sessions_test.mjs checks [chipSessionLines] (static/chip_sessions.js),
// a chip's own one-line-per-session layout (ACS-125). It touches no DOM, so
// it runs directly under node — see TestChipSessionLines, which shells out
// to it.

import assert from "node:assert/strict";
import { ageText, chipSessionLines, formatAge, silentText } from "./static/chip_sessions.js";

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

// a running session with a last activity carries it; a stopped one does not.
assert.equal(
  chipSessionLines([{ agent: "developer", state: "started", last_activity: "2026-10-01T10:00:00Z" }])[0].activity,
  "2026-10-01T10:00:00Z",
);
assert.equal(
  "activity" in chipSessionLines([{ agent: "developer", state: "stopped", last_activity: "2026-10-01T10:00:00Z" }])[0],
  false,
);

// a stale task marks its owner's last line silent.
{
  const lines = chipSessionLines(
    [
      { agent: "developer", state: "ended" },
      { agent: "developer", state: "stopped" },
      { agent: "reviewer", state: "stopped" },
    ],
    { since: "2026-10-01T09:00:00Z", session: "idle" },
    "developer",
  );
  assert.equal(lines[0].silentSince, undefined);
  assert.equal(lines[1].silentSince, "2026-10-01T09:00:00Z");
  assert.equal(lines[2].silentSince, undefined);
}

// a stale task whose owner has no session gets a line of its own.
assert.deepEqual(chipSessionLines([], { since: "2026-10-01T09:00:00Z", session: "none" }, "developer"), [
  { agent: "developer", state: "none", showFocus: false, silentSince: "2026-10-01T09:00:00Z" },
]);

// ages: seconds, minutes, then hours and minutes.
assert.equal(formatAge(12_000), "12s");
assert.equal(formatAge(-5_000), "0s");
assert.equal(formatAge(25 * 60_000), "25m");
assert.equal(formatAge(65 * 60_000), "1h5m");
assert.equal(formatAge(120 * 60_000), "2h");
const now = new Date("2026-10-01T10:00:00Z").getTime();
assert.equal(ageText("2026-10-01T09:59:48Z", now), "12s ago");
assert.equal(silentText("2026-10-01T09:35:00Z", now), "silent 25m");

console.log("ok");
