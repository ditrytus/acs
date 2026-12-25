// next_cards_test.mjs checks which cards the detail of the new page has for a
// task, in which order, and the name of each box (next/cards-state.js). See
// TestNextCards, which shells out to it.
import assert from "node:assert/strict";
import { cardsOf, withHeld } from "./next/cards-state.js";
import { boxKey } from "./next/drafts.js";

assert.equal(boxKey.question("T-1", 7), "answer:T-1:7");
assert.equal(boxKey.item("T-1", 7), "item:T-1:7");
assert.equal(boxKey.status("T-1", "review"), "decide:T-1:review");

const now = Date.parse("2026-01-02T00:00:00Z");
const asked = {
  questions: [
    { id: "T-2", sequence: 3, actor: "developer", question_html: "<p>Other task</p>" },
    { id: "T-1", sequence: 9, actor: "developer", question_html: "<p>Which port?</p>" },
  ],
  items: [
    { id: "T-1", sequence: 8, type: "assumption", actor: "architect", text_html: "<p>No TLS</p>" },
    { id: "T-1", sequence: 4, type: "assumption", actor: "developer", text_html: "<p>Port 8080</p>" },
  ],
};
const moves = ["one", "two", "three", "four"].map((name) => ({ name, to: name }));
const waiting = (agent) => ({ agent, state: "waiting" });
const task = {
  id: "T-1",
  status: "review",
  owner: "human",
  category: "active",
  open_question: "Which port?",
  question_sequence: 9,
  open_items: [{ type: "assumption", count: 2 }],
  moves,
  sessions: [waiting("reviewer"), waiting("developer"), { agent: "deployer", state: "closed" }],
};
const keys = (t, answer = asked) => cardsOf(t, now, answer).map((c) => c.key);

// A question, the assumptions by sequence, the status, then each session that
// waits, by agent.
assert.deepEqual(keys(task), [
  "answer:T-1:9",
  "item:T-1:4",
  "item:T-1:8",
  "decide:T-1:review",
  "permission:T-1:developer",
  "permission:T-1:reviewer",
]);
const cards = cardsOf(task, now, asked);
assert.deepEqual(
  cards.map((c) => c.kind),
  ["question", "assumption", "assumption", "status", "permission", "permission"],
);
assert.equal(cards[0].html, "<p>Which port?</p>");
assert.equal(cards[0].actor, "developer");
assert.equal(cards[3].need, "review");
assert.deepEqual(
  cards[3].moves.map((m) => m.name),
  ["one", "two", "three"],
);

// The texts can be older than the list: a question that the task no longer has
// open gives no card.
assert.deepEqual(keys({ ...task, question_sequence: 12, owner: "developer", open_items: undefined, sessions: [] }), []);

// The kind of the status card.
assert.equal(cardsOf({ ...task, status: "proposed" }, now, asked)[3].need, "proposal");
assert.equal(cardsOf({ ...task, status: "blocked" }, now, asked)[3].need, "blocked");

// A task that needs nothing, and a task that is done, have no card.
const quiet = { id: "T-1", status: "in-development", owner: "developer", category: "active" };
assert.deepEqual(keys(quiet), []);
assert.deepEqual(keys({ ...quiet, status: "done", owner: "human", category: "done" }), []);

// The list of tasks says that nothing is open: an older answer of the texts
// gives no card. Texts that have not arrived give none yet.
assert.deepEqual(keys({ ...task, open_question: undefined, open_items: undefined, owner: "developer", sessions: [] }), []);
assert.deepEqual(keys({ ...task, owner: "developer", sessions: [] }, {}), []);

// A card that the board no longer needs keeps its place and says that it is
// gone; a card that the board still needs is not doubled.
const [question, first, second] = cards;
const merged = withHeld([first, second], [question, second]);
assert.deepEqual(
  merged.map((c) => [c.key, Boolean(c.gone)]),
  [
    ["answer:T-1:9", true],
    ["item:T-1:4", false],
    ["item:T-1:8", false],
  ],
);
assert.deepEqual(withHeld([first], []), [first]);
