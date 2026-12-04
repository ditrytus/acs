// Which cards the detail of a task has, one for each thing that waits for the
// human. Nothing here touches the page.

import { boxKey } from "./drafts.js";
import { statusNeed, waitingSessions } from "./needs.js";

// The kinds of cards, in the order of the detail.
const KINDS = ["question", "assumption", "status", "permission"];

// How many of the task's moves the status card has.
const ON_CARD = 3;

// cardKey returns the key of a card of task: that of its box, for the sequence
// of its question or assumption or for the status. A card of a permission has
// no box, and its key names the agent of the session that waits.
const cardKey = (kind, task, id) => (kind === "permission" ? `permission:${task}:${id}` : boxKey[kind](task, id));

const card = (kind, task, id, facts) => ({ kind, task: task.id, key: cardKey(kind, task.id, id), ...facts });

// open returns the items of list that belong to task, by their sequence.
const open = (list, task) => (list || []).filter((item) => item.id === task.id).sort((a, b) => a.sequence - b.sequence);

// How long the page waits before it asks again for what waits, after a read
// that failed, in milliseconds.
const RETRY = 5000;

const NOTHING = { questions: [], assumptions: [] };

// createAsked keeps the answer of `GET /api/needs-you` for the task of the open
// detail. read reads it again when the list gave a new item for a task with a
// question or an assumption, with the signal that can stop the request; its
// caller never runs two reads at once. of returns the answer for task. draw
// draws the answer, and again asks for a later call of read.
export function createAsked({ fetch, draw, again }) {
  let id;
  let readFor;
  let answer = NOTHING;
  return {
    of: (task) => (task.id === id ? answer : NOTHING),
    async read(task, signal) {
      if (task === readFor) return;
      readFor = task;
      const open = task.open_question || task.open_assumptions;
      // A later question must not show the text of an earlier one.
      if (!open || task.id !== id) answer = NOTHING;
      id = task.id;
      if (!open) return;
      try {
        const res = await fetch("/api/needs-you", { signal });
        if (!res.ok) throw new Error(`/api/needs-you: ${res.status}`);
        answer = await res.json();
        draw();
      } catch (err) {
        console.error("acs dashboard: could not load what waits", err);
        setTimeout(() => {
          if (readFor !== task) return;
          readFor = null;
          again();
        }, RETRY);
      }
    },
  };
}

// cardsOf returns the cards of task, an item of the answer of `GET
// /api/tasks`, at the time now. asked is the answer of `GET /api/needs-you`,
// which has the text of each question and assumption. It can be older than
// task, so task says which question is open. lost says that the
// board does not answer.
export function cardsOf(task, now, asked, lost) {
  const text = (kind, item, html) => card(kind, task, item.sequence, { sequence: item.sequence, actor: item.actor, html });
  const questions = task.open_question ? open(asked.questions, task).filter((q) => q.sequence === task.question_sequence) : [];
  const assumptions = task.open_assumptions ? open(asked.assumptions, task) : [];
  const own = statusNeed(task);
  const waiting = waitingSessions(task, now, lost).sort((a, b) => a.agent.localeCompare(b.agent));
  return [
    ...questions.map((q) => text("question", q, q.question_html)),
    ...assumptions.map((a) => text("assumption", a, a.text_html)),
    ...(own ? [card("status", task, task.status, { need: own, moves: (task.moves || []).slice(0, ON_CARD) })] : []),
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
