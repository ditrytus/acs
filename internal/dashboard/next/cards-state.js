// Which cards the detail of a task has, one for each thing that waits for the
// human. Nothing here touches the page.

import { needsOf } from "./needs.js";
import { OVER, sessionKind } from "./row.js";

// The kinds of cards, in the order of the detail.
const KINDS = ["question", "assumption", "status", "permission"];

// The needs that a status of the human makes.
const OF_STATUS = ["proposal", "review", "blocked"];

// How many of the task's moves the status card has.
const ON_CARD = 3;

// boxKey names the card of the thing id of task, and the text of its box: an
// answer by the sequence of its question, an objection by the sequence of its
// assumption, a note for a move by the status. The card of a permission has no
// box; its key names the session's agent.
export const boxKey = {
  question: (task, sequence) => `answer:${task}:${sequence}`,
  assumption: (task, sequence) => `assume:${task}:${sequence}`,
  status: (task, status) => `decide:${task}:${status}`,
  permission: (task, agent) => `permission:${task}:${agent}`,
};

const card = (kind, task, id, facts) => ({ kind, task: task.id, key: boxKey[kind](task.id, id), ...facts });

// open returns the items of list that belong to task, by their sequence.
const open = (list, task) => (list || []).filter((item) => item.id === task.id).sort((a, b) => a.sequence - b.sequence);

// cardsOf returns the cards of task, an item of the answer of `GET
// /api/tasks`, at the time now. asked is the answer of `GET /api/needs-you`,
// which has the text of each question and assumption.
export function cardsOf(task, now, asked) {
  const text = (kind, html, item) => card(kind, task, item.sequence, { sequence: item.sequence, actor: item.actor, html });
  const questions = task.open_question ? open(asked.questions, task) : [];
  const assumptions = task.open_assumptions ? open(asked.assumptions, task) : [];
  const own = needsOf(task, now).find((n) => OF_STATUS.includes(n.kind));
  const waiting = (task.sessions || [])
    .filter((s) => !OVER.has(s.state) && sessionKind(s, now) === "waiting")
    .sort((a, b) => a.agent.localeCompare(b.agent));
  return [
    ...questions.map((q) => text("question", q.question_html, q)),
    ...assumptions.map((a) => text("assumption", a.text_html, a)),
    ...(own ? [card("status", task, task.status, { need: own.kind, moves: (task.moves || []).slice(0, ON_CARD) })] : []),
    ...waiting.map((session) => card("permission", task, session.agent, { agent: session.agent, session })),
  ];
}

const before = (a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || (a.sequence || 0) - (b.sequence || 0);

// withHeld adds to cards each card of held that they lack, at its place, and
// marks it as gone: the board no longer has its need.
export function withHeld(cards, held) {
  const keys = new Set(cards.map((c) => c.key));
  const gone = held.filter((c) => !keys.has(c.key)).map((c) => ({ ...c, gone: true }));
  return gone.length ? [...cards, ...gone].sort(before) : cards;
}
