// next_needs_test.mjs checks [needsOf] (next/needs.js): what a task needs from
// the human, and what the chip of each need says. See TestNextNeeds, which
// shells out to it.
import assert from "node:assert/strict";
import { needsOf } from "./next/needs.js";

const now = Date.parse("2026-01-01T12:00:00Z");
const task = (more) => ({ id: "T-1", status: "in-development", category: "active", owner: "developer", ...more });
const session = (state, more) => ({ agent: "developer", state, ...more });
const labels = (more) => needsOf(task(more), now).map((n) => `${n.kind}:${n.label}`);

assert.deepEqual(labels({}), []);

assert.deepEqual(labels({ open_question: "Which port?" }), ["question:question"]);
assert.equal(needsOf(task({ open_question: "Which port?" }), now)[0].title, "Which port?");

assert.deepEqual(labels({ open_items: [{ type: "assumption", count: 1 }] }), ["assumption:1 assumption"]);
assert.deepEqual(labels({ open_items: [{ type: "assumption", count: 3 }] }), ["assumption:3 assumptions"]);

// A status that the human owns is a proposal in proposed, blocked in blocked,
// and a review in every other status that is not done.
const owned = (status, category) => labels({ status, category, owner: "human" });
assert.deepEqual(owned("proposed", "todo"), ["proposal:proposal"]);
assert.deepEqual(owned("blocked", "frozen"), ["blocked:blocked"]);
assert.deepEqual(owned("human-review", "active"), ["review:review"]);
assert.deepEqual(owned("draft", "todo"), ["review:review"]);
assert.deepEqual(owned("done", "done"), []);
assert.deepEqual(labels({ status: "blocked", owner: "coordinator" }), []);

// A permission says what the session waits for, when the board gives it.
assert.deepEqual(labels({ sessions: [session("waiting", { waits: "waits for a permission to use Bash" })] }), [
  "permission:waits for a permission to use Bash",
]);
assert.deepEqual(labels({ sessions: [session("waiting")] }), ["permission:permission"]);
// One need for the task, with the words of a session that has them.
assert.deepEqual(
  labels({ sessions: [session("waiting"), session("waiting", { agent: "reviewer", waits: "waits for the approval of its plan" })] }),
  ["permission:waits for the approval of its plan"],
);
// A session that is over waits for nothing, and neither does one whose process
// is gone or that does not wait.
assert.deepEqual(labels({ sessions: [session("closed"), session("ended"), session("started"), session("waiting", { process_gone: true })] }), []);

// A failed triggered move says the move, the action and what it printed.
const failed = { on: "merged", to: "done", action: "free-worktree", output: 'action "free-worktree" failed: exit code 1: the worktree has changes' };
assert.deepEqual(labels({ failed_move: failed }), ["failed move:failed move"]);
assert.equal(
  needsOf(task({ status: "human-review", failed_move: failed }), now)[0].title,
  'human-review -> done (on merged), action free-worktree\naction "free-worktree" failed: exit code 1: the worktree has changes',
);

// More than one need, in the order of the chips.
assert.deepEqual(
  labels({ status: "proposed", category: "todo", owner: "human", open_question: "Which?", open_items: [{ type: "assumption", count: 2 }], sessions: [session("waiting")], failed_move: failed }),
  ["question:question", "assumption:2 assumptions", "proposal:proposal", "permission:permission", "failed move:failed move"],
);
// An assumption stays a need of a task that is done.
assert.deepEqual(labels({ status: "done", category: "done", owner: undefined, open_items: [{ type: "assumption", count: 1 }] }), ["assumption:1 assumption"]);

// While the board does not answer, no session is said to wait.
assert.deepEqual(needsOf(task({ open_question: "Which port?", sessions: [session("waiting")] }), now, true).map((n) => n.kind), ["question"]);
