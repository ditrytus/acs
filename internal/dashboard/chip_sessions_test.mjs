// chip_sessions_test.mjs checks [chipSessionLines] (static/chip_sessions.js),
// a chip's own one-line-per-session layout (ACS-125). It touches no DOM, so
// it runs directly under node — see TestChipSessionLines, which shells out
// to it.

import assert from "node:assert/strict";
import { ageText, chipSessionLines, formatAge, silentText, toolAgeText } from "./static/chip_sessions.js";

// one session: one line, its own agent and state, no focus control — this
// session cannot be focused (no backend ref recorded).
assert.deepEqual(chipSessionLines([{ agent: "developer", state: "started" }]), [
  { agent: "developer", state: "started", showFocus: false, indices: [0] },
]);

// two sessions, of different agents: one line each, in the given order.
assert.deepEqual(
  chipSessionLines([
    { agent: "developer", state: "started", can_focus: true, ref: "workspace:12" },
    { agent: "reviewer", state: "waiting" },
  ]),
  [
    { agent: "developer", state: "started", showFocus: true, indices: [0] },
    { agent: "reviewer", state: "waiting", showFocus: false, indices: [1] },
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
  assert.deepEqual(
    lines.map((l) => [l.agent, l.state, l.silentSince]),
    [
      ["developer", "stopped", "2026-10-01T09:00:00Z"],
      ["reviewer", "stopped", undefined],
      ["developer", "ended", undefined],
    ],
  );
}

// a stale task whose owner has no session gets a line of its own.
assert.deepEqual(chipSessionLines([], { since: "2026-10-01T09:00:00Z", session: "none" }, "developer"), [
  { agent: "developer", state: "none", showFocus: false, indices: [], silentSince: "2026-10-01T09:00:00Z" },
]);

const summary = (lines) => lines.map((l) => [l.agent, l.state, l.count, l.indices]);

// two closed and one running of one agent: the running line, then "closed ×2".
assert.deepEqual(
  summary(
    chipSessionLines([
      { agent: "developer", state: "closed" },
      { agent: "developer", state: "started" },
      { agent: "developer", state: "closed" },
    ]),
  ),
  [
    ["developer", "started", undefined, [1]],
    ["developer", "closed", 2, [0, 2]],
  ],
);

// closed sessions of two agents: two groups, in the order of their first session.
assert.deepEqual(
  summary(
    chipSessionLines([
      { agent: "reviewer", state: "closed" },
      { agent: "developer", state: "closed" },
      { agent: "reviewer", state: "closed" },
      { agent: "developer", state: "closed" },
    ]),
  ),
  [
    ["reviewer", "closed", 2, [0, 2]],
    ["developer", "closed", 2, [1, 3]],
  ],
);

// a lone closed session has no count.
assert.equal("count" in chipSessionLines([{ agent: "developer", state: "closed" }])[0], false);

// ended and closed of one agent are two lines.
assert.deepEqual(
  summary(
    chipSessionLines([
      { agent: "developer", state: "ended" },
      { agent: "developer", state: "closed" },
      { agent: "developer", state: "ended" },
    ]),
  ),
  [
    ["developer", "ended", 2, [0, 2]],
    ["developer", "closed", undefined, [1]],
  ],
);

// stopped sessions keep a line each, and a grouped line has no focus control.
assert.equal(
  chipSessionLines([
    { agent: "developer", state: "stopped" },
    { agent: "developer", state: "stopped" },
  ]).length,
  2,
);
assert.equal(
  chipSessionLines([
    { agent: "developer", state: "closed", can_focus: true, ref: "workspace:1" },
    { agent: "developer", state: "closed", can_focus: true, ref: "workspace:2" },
  ])[0].showFocus,
  false,
);

// the silent mark lands on the owner's grouped line when the owner has only
// closed sessions.
{
  const lines = chipSessionLines(
    [
      { agent: "developer", state: "closed" },
      { agent: "developer", state: "closed" },
    ],
    { since: "2026-10-01T09:00:00Z", session: "idle" },
    "developer",
  );
  assert.equal(lines.length, 1);
  assert.equal(lines[0].count, 2);
  assert.equal(lines[0].silentSince, "2026-10-01T09:00:00Z");
}

// ages: seconds, minutes, then hours and minutes.
assert.equal(formatAge(12_000), "12s");
assert.equal(formatAge(-5_000), "0s");
assert.equal(formatAge(25 * 60_000), "25m");
assert.equal(formatAge(65 * 60_000), "1h5m");
assert.equal(formatAge(120 * 60_000), "2h");
const now = new Date("2026-10-01T10:00:00Z").getTime();
assert.equal(ageText("2026-10-01T09:59:48Z", now), "12s ago");
assert.equal(toolAgeText("2026-10-01T09:59:20Z", now), "for 40s");
assert.deepEqual(
  chipSessionLines([
    { agent: "developer", state: "started", last_activity: "t1", in_tool: "Bash", in_tool_since: "t2" },
  ]),
  [{ agent: "developer", state: "started", showFocus: false, indices: [0], activity: "t2", tool: "Bash" }],
);
assert.equal(silentText("2026-10-01T09:35:00Z", now), "silent 25m");

// a live session whose process is gone: the line says so, with the age since
// the dashboard first saw that, and not the age of its last tool use.
{
  const [line] = chipSessionLines([
    {
      agent: "developer",
      state: "started",
      last_activity: "2026-10-01T09:00:00Z",
      process_gone: true,
      process_gone_since: "2026-10-01T09:59:00Z",
    },
  ]);
  assert.equal(line.gone, true);
  assert.equal(line.activity, "2026-10-01T09:59:00Z");
}

console.log("ok");
