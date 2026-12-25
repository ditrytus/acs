// next_badge_test.mjs checks [createBadge] (next/badge.js): the title and the
// app's badge carry the count of the tasks that need the human. See
// TestNextBadge, which shells out to it.
import assert from "node:assert/strict";
import { createBadge } from "./next/badge.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const quiet = { id: "T-1", status: "in-development", category: "active", owner: "developer" };
const asked = { ...quiet, id: "T-2", open_question: "Which port?", open_items: [{ type: "assumption", count: 2 }] };
const offered = { ...quiet, id: "T-3", status: "proposed", owner: "human" };

function browser() {
  const calls = [];
  const navigator = {
    setAppBadge: async (n) => void calls.push(["set", n]),
    clearAppBadge: async () => void calls.push(["clear"]),
  };
  const document = { title: "acs dashboard" };
  return { calls, navigator, document };
}

// A task with several needs counts once. The same count is not set again.
{
  const { calls, navigator, document } = browser();
  const show = createBadge({ navigator, document });
  show([quiet, asked, offered], "demo", now);
  show([quiet, asked, offered], "demo", now + 1000);
  assert.deepEqual(calls, [["set", 2]]);
  assert.equal(document.title, "(2) demo dashboard");

  // With no need left, the badge is cleared, not set to 0.
  show([quiet], "demo", now);
  assert.deepEqual(calls, [["set", 2], ["clear"]]);
  assert.equal(document.title, "demo dashboard");
}

// The first count of zero clears a badge that an earlier window left.
{
  const { calls, navigator, document } = browser();
  createBadge({ navigator, document })([quiet], "demo", now);
  assert.deepEqual(calls, [["clear"]]);
}

// With no name yet, the title keeps its own.
{
  const { navigator, document } = browser();
  const show = createBadge({ navigator, document });
  show([asked], "", now);
  show([asked], "", now);
  assert.equal(document.title, "(1) acs dashboard");
  show([quiet], "", now);
  assert.equal(document.title, "acs dashboard");
}

// A browser with no badge call, or one that refuses it, gets no error.
{
  const unhandled = [];
  process.on("unhandledRejection", (err) => unhandled.push(err));
  const refuse = async () => {
    throw new Error("NotAllowedError");
  };
  for (const navigator of [{}, { setAppBadge: refuse, clearAppBadge: refuse }]) {
    const document = { title: "acs dashboard" };
    const show = createBadge({ navigator, document });
    show([asked], "demo", now);
    show([quiet], "demo", now);
    assert.equal(document.title, "demo dashboard");
  }
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert.deepEqual(unhandled, []);
}

// A call that did nothing is sent again: one that was refused, and one made
// before the page moved into the window of the installed app.
{
  let refused = true;
  const calls = [];
  const navigator = {
    setAppBadge: async (n) => {
      calls.push(n);
      if (refused) throw new Error("NotAllowedError");
    },
    clearAppBadge: async () => {},
  };
  const modes = new EventTarget();
  const queries = [];
  const matchMedia = (query) => (queries.push(query), modes);
  const show = createBadge({ navigator, document: { title: "acs dashboard" }, matchMedia });
  const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

  show([asked], "demo", now);
  await settle();
  refused = false;
  show([asked], "demo", now);
  await settle();
  show([asked], "demo", now);
  assert.deepEqual(calls, [1, 1]);

  assert.deepEqual(queries, ["(display-mode: standalone)"]);
  modes.dispatchEvent(new Event("change"));
  show([asked], "demo", now);
  assert.deepEqual(calls, [1, 1, 1]);
}
