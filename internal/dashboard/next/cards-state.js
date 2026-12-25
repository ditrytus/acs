// Which cards the detail of a task has, one for each thing that waits for the
// human. Nothing here touches the page.

import { boxKey } from "./drafts.js";
import { statusNeed, waitingSessions } from "./needs.js";

// The groups of cards, in the order of the detail.
const GROUPS = ["question", "item", "status", "permission"];

// How many of the task's moves the status card has.
const ON_CARD = 3;

// cardKey returns the key of a card of task: that of its box, for the sequence
// of its question or item or for the status. A card of a permission has
// no box, and its key names the agent of the session that waits.
const cardKey = (group, task, id) => (group === "permission" ? `permission:${task}:${id}` : boxKey[group](task, id));

// A card has its group, and its kind: the type of its item, or its group.
const card = (group, task, id, facts) => ({ group, kind: group, task: task.id, key: cardKey(group, task.id, id), ...facts });

// open returns the items of list that belong to task, by their sequence.
const open = (list, task) => (list || []).filter((item) => item.id === task.id).sort((a, b) => a.sequence - b.sequence);

// cardsOf returns the cards of task, an item of the answer of `GET
// /api/tasks`, at the time now. asked is the answer of `GET /api/needs-you`,
// which has the text of each question and item. It can be older than
// task, so task says which question is open. lost says that the
// board does not answer.
export function cardsOf(task, now, asked, lost) {
  const text = (group, item, html, facts) => card(group, task, item.sequence, { sequence: item.sequence, actor: item.actor, html, ...facts });
  const questions = task.open_question ? open(asked.questions, task).filter((q) => q.sequence === task.question_sequence) : [];
  const items = task.open_items ? open(asked.items, task) : [];
  const own = statusNeed(task);
  const waiting = waitingSessions(task, now, lost).sort((a, b) => a.agent.localeCompare(b.agent));
  return [
    ...questions.map((q) => text("question", q, q.question_html)),
    ...items.map((i) => text("item", i, i.text_html, { kind: i.type, verb: i.verb, response: i.response, outcomes: i.outcomes })),
    ...(own ? [card("status", task, task.status, { need: own, moves: (task.moves || []).slice(0, ON_CARD) })] : []),
    ...waiting.map((session) => card("permission", task, session.agent, { agent: session.agent, session })),
  ];
}

const before = (a, b) => GROUPS.indexOf(a.group) - GROUPS.indexOf(b.group) || (a.sequence || 0) - (b.sequence || 0);

// withHeld adds to cards each card of held that they lack, at its place, and
// marks it as gone: the board no longer has its need.
export function withHeld(cards, held) {
  const keys = new Set(cards.map((c) => c.key));
  const gone = held.filter((c) => !keys.has(c.key)).map((c) => ({ ...c, gone: true }));
  return gone.length ? [...cards, ...gone].sort(before) : cards;
}
