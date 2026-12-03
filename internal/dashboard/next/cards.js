// The cards of the detail: one for each thing that waits for the human, each
// with its own box. A card with a box is made once. The page then reads the
// text of the box and never writes it, so a new drawing leaves its text, its
// size, its caret and its focus as they are.

import { h } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import htm from "htm";
import { focusWindow, needsText, post, say, taskPath, windows } from "./actions.js";
import { cardsOf, withHeld } from "./cards-state.js";
import { createDrafts } from "./drafts.js";
import { sessionLine } from "./row.js";
import { browserStorage } from "./store.js";

const html = htm.bind(h);

// How long the page waits before it asks again for the texts that it could not
// read, in milliseconds.
const RETRY = 5000;

const NOTHING = { questions: [], assumptions: [] };

const drafts = createDrafts(browserStorage);

// What each card that was used is doing, by its key. It lives outside the
// components, so that the answer to a send finds it after the human opened
// another task.
const states = new Map();

const stateOf = (key) => {
  if (!states.has(key)) states.set(key, { sending: false, error: "", closed: false, sent: null, card: null });
  return states.get(key);
};

// The id of the task of the open detail, and what draws its cards again.
let current = "";
let redraw = () => {};

// The words of a card for a text that is missing.
const MISSING = {
  answer: "An answer needs a text.",
  object: "An objection needs a text.",
  move: "This move needs a note: say why.",
};

// requestOf returns the path and the body of the write that action of card
// makes with text.
function requestOf(card, action, text, move) {
  const path = taskPath(card.task);
  if (action === "answer") return [`${path}/answer`, { question: card.sequence, text: text.trim() }];
  if (action === "ack") return [`${path}/ack`, { sequences: [card.sequence] }];
  if (action === "object") return [`${path}/reject`, { sequence: card.sequence, note: text.trim() }];
  return [`${path}/move`, { to: move.to, transition: move.name, note: text.trim() }];
}

// send writes action of card with the text of its box. task is the item of the
// list that the card is drawn from, and move the move of the action "move".
async function send(card, task, action, text = "", move) {
  const state = stateOf(card.key);
  if (state.sending) return;
  if (action !== "ack" && needsText({ move }) && !text.trim()) {
    state.error = MISSING[action];
    state.missing = true;
    redraw();
    return;
  }
  Object.assign(state, { sending: true, error: "", missing: false, card });
  redraw();
  try {
    await post(...requestOf(card, action, text, move));
    // An answered question or a closed assumption never opens again, so its
    // buttons stay disabled. A task can return to a status.
    state.sent = card.kind === "status" ? task : true;
    if (action !== "ack") drafts.drop(card.key, text);
  } catch (err) {
    state.closed = Boolean(err.answer?.question_closed);
    state.error = state.closed ? "This question is already closed. Your text stays here." : err.message;
    if (current !== card.task) say(`${card.task}: ${err.message}`);
  }
  state.sending = false;
  redraw();
}

// useAsked returns the answer of `GET /api/needs-you`, which it reads again
// each time the list gives a new item for a task with a question or an
// assumption.
function useAsked(task) {
  const [asked, setAsked] = useState(NOTHING);
  const reads = useRef({ started: 0, applied: 0 });
  useEffect(() => {
    if (!task.open_question && !task.open_assumptions) {
      // A later question must not show the text of this one.
      setAsked(NOTHING);
      return;
    }
    let retry;
    let replaced = false;
    const read = async () => {
      const mine = ++reads.current.started;
      try {
        const res = await fetch("/api/needs-you");
        if (!res.ok) throw new Error(`/api/needs-you: ${res.status}`);
        const answer = await res.json();
        // A later change of the task does not stop this read. Its answer is
        // ignored only if it arrives after the answer to a later read.
        if (mine < reads.current.applied) return;
        reads.current.applied = mine;
        setAsked(answer);
      } catch (err) {
        console.error("acs dashboard: could not load what waits", err);
        if (!replaced) retry = setTimeout(read, RETRY);
      }
    };
    read();
    return () => {
      replaced = true;
      clearTimeout(retry);
    };
  }, [task]);
  return asked;
}

// Box is the text field of one card. It gets the kept text when it is made.
function Box({ card, box, short, placeholder, busy, onSend }) {
  useLayoutEffect(() => {
    box.current.value = drafts.get(card.key);
  }, []);
  const typed = (e) => {
    drafts.set(card.key, e.target.value);
    const state = stateOf(card.key);
    if (state.missing) {
      Object.assign(state, { error: "", missing: false });
      redraw();
    }
  };
  const keyed = (e) => {
    if (e.key !== "Enter" || !(e.metaKey || e.ctrlKey) || e.isComposing) return;
    e.preventDefault();
    onSend();
  };
  return html`<textarea ref=${box} class=${short ? "short" : ""} aria-label=${placeholder} placeholder=${placeholder} readOnly=${busy} onInput=${typed} onKeyDown=${keyed} />`;
}

const Heading = ({ card, verb }) =>
  html`<div class="nh"><span class="chip need">${card.kind}</span><b>${card.actor}</b> ${verb} · #${card.sequence}</div>
    <div class="md clip" dangerouslySetInnerHTML=${{ __html: card.html }} />`;

function Question({ card, task, box, off, busy }) {
  const answer = () => off || send(card, task, "answer", box.current.value);
  return html`<${Heading} card=${card} verb="asks" />
    <${Box} card=${card} box=${box} placeholder="Your answer" busy=${busy} onSend=${answer} />
    <div class="pf">
      <span class="hint">Goes to this question only (#${card.sequence}) · ⌘↵</span>
      <button type="button" class="mini pri" disabled=${off} onClick=${answer}>Answer</button>
    </div>`;
}

function Assumption({ card, task, box, off, busy }) {
  const ack = () => off || send(card, task, "ack");
  const object = () => off || send(card, task, "object", box.current.value);
  const keyed = () => (box.current.value.trim() ? object() : ack());
  return html`<${Heading} card=${card} verb="assumed" />
    <${Box} card=${card} box=${box} short placeholder="Only when you object: say what to do in its place" busy=${busy} onSend=${keyed} />
    <div class="pf">
      <span class="hint">⌘↵: “Acknowledge” if the box is empty, else “Object with this text”</span>
      <button type="button" class="mini" disabled=${off} onClick=${object}>Object with this text</button>
      <button type="button" class="mini pri" disabled=${off} onClick=${ack}>Acknowledge</button>
    </div>`;
}

const WAITS_FOR = { proposal: "your proposal", review: "your review", blocked: "your word: it is blocked" };

function Status({ card, task, box, off, busy }) {
  const move = (m) => off || !m || send(card, task, "move", box.current.value, m);
  return html`<div class="nh"><span class="chip need">${card.need}</span>This task waits for ${WAITS_FOR[card.need]}.</div>
    <${Box} card=${card} box=${box} short placeholder="A note for the move; a send-back needs one" busy=${busy} onSend=${() => move(card.moves[0])} />
    <div class="pf">
      <span class="hint">The note goes with the move you press · ⌘↵ presses the first</span>
      ${card.moves.map(
        (m, i) => html`<button key=${m.name} type="button" class=${`mv${i ? "" : " pri"}`} data-act="move" data-move=${m.name} title=${`Move to ${m.to}`} disabled=${off} onClick=${() => move(m)}>→ ${m.name}</button>`,
      )}
    </div>`;
}

function Permission({ card, task, now }) {
  const session = windows(task).find((s) => s.agent === card.agent);
  return html`<div class="nh">
      <span class="chip need">permission</span><b>${card.agent}</b> ${card.session.waits || "waits in its window"}
      <span>· <span class="age">${sessionLine(card.session, now).age}</span></span>
    </div>
    <div class="pf">
      <span class="hint">It can only be answered in the session's window</span>
      ${session ? html`<button type="button" class="nav" onClick=${() => focusWindow(task, session)}>⧉ go to the window</button>` : null}
    </div>`;
}

const VIEWS = { question: Question, assumption: Assumption, status: Status, permission: Permission };

function Card({ card, task, now }) {
  const box = useRef(null);
  const state = states.get(card.key);
  const busy = Boolean(state?.sending);
  // After a send that the board accepted, the buttons stay disabled until the
  // board drops the need of the card.
  const off = busy || Boolean(card.gone || state?.closed) || state?.sent === true || state?.sent === task;
  const View = VIEWS[card.kind];
  return html`<div class="ncard" data-card=${card.kind}>
    <${View} card=${card} task=${task} now=${now} box=${box} off=${off} busy=${busy} />
    ${state?.error ? html`<div class="pe" role="alert">${state.error}</div>` : null}
  </div>`;
}

// Cards shows the cards of task, an item of the answer of `GET /api/tasks`. A
// card whose send is on its way, or was refused, stays when the board no
// longer has its need, so that its text is not lost; a refusal is forgotten
// when the human leaves the task.
export function Cards({ task, now, lost }) {
  const [, setDrawn] = useState(0);
  const asked = useAsked(task);
  current = task.id;
  useEffect(() => {
    redraw = () => setDrawn((n) => n + 1);
    return () => {
      // The cards of the next task are drawn before this runs.
      if (current === task.id) current = "";
      for (const [key, state] of states) {
        if (key.split(":")[1] === task.id && !state.sending) Object.assign(state, { error: "", closed: false, missing: false });
      }
    };
  }, []);
  const held = [...states.values()].filter((s) => s.card?.task === task.id && (s.sending || (s.error && !s.missing))).map((s) => s.card);
  const cards = withHeld(cardsOf(task, now, asked, lost), held);
  if (!cards.length) return null;
  return html`<div class="d-needs">
    ${cards.map((card) => html`<${Card} key=${card.key} card=${card} task=${task} now=${now} />`)}
  </div>`;
}
