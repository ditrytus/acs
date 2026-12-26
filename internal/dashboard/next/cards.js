// The cards of the detail: one for each thing that waits for the human, each
// with its own box. A card with a box is made once. The page then reads the
// text of the box and never writes it, so a new drawing leaves its text, its
// size, its caret and its focus as they are.

import { h } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import htm from "htm";
import { focusKey, focusWindow, needsText, post, say, taskPath, windows } from "./actions.js";
import { cardsOf, withHeld } from "./cards-state.js";
import { createDrafts } from "./drafts.js";
import { sessionLine } from "./row.js";
import { SendButton, during, sendingOf } from "./sending.js";
import { elapsedLine } from "./sending-state.js";
import { browserStorage } from "./store.js";

const html = htm.bind(h);

const drafts = createDrafts(browserStorage);

// What each card that was used is doing, by its key. It lives outside the
// components, so that the answer to a send finds it after the human opened
// another task.
const states = new Map();

const stateOf = (key) => {
  if (!states.has(key)) states.set(key, { error: "", closed: false, sent: null, card: null });
  return states.get(key);
};

// The id of the task of the open detail, and what draws its cards again.
let current = "";
let redraw = () => {};

// The words of a card for a text that is missing.
const MISSING = {
  answer: "An answer needs a text.",
  object: "An objection needs a text.",
  close: "This outcome needs a note.",
  move: "This move needs a note: say why.",
};

// requestOf returns the path and the body of the write that action of card
// makes with text. move is the move, or the outcome of an item.
function requestOf(card, action, text, move) {
  const path = taskPath(card.task);
  if (action === "answer") return [`${path}/answer`, { question: card.sequence, text: text.trim() }];
  if (action === "close") {
    return [`${path}/items/${card.sequence}/close`, { outcome: move.name, note: move.takesNote ? text.trim() : "" }];
  }
  return [`${path}/move`, { to: move.to, transition: move.name, note: text.trim() }];
}

// send writes action of card with the text of its box. task is the item of the
// list that the card is drawn from, and move the move of the action "move", or
// the outcome of an item.
async function send(card, task, action, text = "", move) {
  const state = stateOf(card.key);
  if (sendingOf(card.key)) return;
  const needs = move?.note_required ?? needsText({ move });
  if (needs && !text.trim()) {
    state.error = MISSING[move?.missing || action];
    state.missing = true;
    redraw();
    return;
  }
  Object.assign(state, { error: "", missing: false, card });
  const facts = { task: card.task, action, move: move?.name, word: move?.busy, seen: () => current === card.task };
  try {
    await during(card.key, facts, () => post(...requestOf(card, action, text, move)));
    // An answered question or a closed item never opens again, so its
    // buttons stay disabled. A task can return to a status.
    state.sent = card.kind === "status" ? task : true;
    if (move?.takesNote !== false) drafts.drop(card.key, text);
  } catch (err) {
    state.closed = Boolean(err.answer?.question_closed);
    state.error = state.closed ? "This question is already closed. Your text stays here." : err.message;
    if (current !== card.task) say(`${card.task}: ${err.message}`);
  }
  redraw();
}

// The line under the text field of card: what it says when nothing is sent, or
// while a request has run for a time, how long that is.
function Hint({ card, children }) {
  const request = sendingOf(card.key);
  return html`<span class="hint">${(request && elapsedLine(request, Date.now())) || children}</span>`;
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
      <${Hint} card=${card}>Goes to this question only (#${card.sequence}) · ⌘↵<//>
      <${SendButton} class="mini pri" busy=${busy} action="answer" disabled=${off} onClick=${answer}>Answer<//>
    </div>`;
}

const title = (name) => name.charAt(0).toUpperCase() + name.slice(1);

// Choice is the card of an item with a choice: a box, and a button for each
// option. Each button takes the note of the box. No button is the main one, so
// that no key press chooses for the human.
function Choice({ card, task, box, off, busy }) {
  const choose = (o) => () => off || send(card, task, "close", box.current.value, { ...o, takesNote: true, missing: "close" });
  return html`<${Heading} card=${card} verb=${card.verb} />
    <${Box} card=${card} box=${box} short placeholder="A note, if you want one" busy=${busy} onSend=${() => {}} />
    <div class="pf">
      <${Hint} card=${card}>The note goes with the button you press<//>
      ${card.outcomes.map(
        (o) => html`<${SendButton} key=${o.name} class="mini" busy=${sendingOf(card.key)?.move === o.name} action="close" word=${o.busy} disabled=${off} onClick=${choose(o)}>${o.label}<//>`,
      )}
    </div>`;
}

// Item is the card of an item: a box, and a button for each outcome that the
// human can choose. When one outcome needs a note and others do not, it is the
// objection to the item. A card whose item takes an answer has no objection:
// each outcome sends the text of the box.
function Item({ card, task, box, off, busy }) {
  if (card.response === "choice") return Choice({ card, task, box, off, busy });
  const free = card.outcomes.filter((o) => !o.note_required);
  const noted = card.outcomes.filter((o) => o.note_required);
  const answers = card.response === "text";
  const objects = !answers && free.length > 0 && noted.length === 1;
  const label = (o) => (o.note_required && objects ? "Object with this text" : title(o.name));
  // Beside an objection, the other outcomes take no note.
  const choose = (o) => () => off || send(card, task, "close", box.current.value, { ...o, takesNote: !objects || o.note_required, missing: objects ? "object" : "close" });
  const first = free[0] || noted[0];
  const keyed = () => choose(objects && box.current.value.trim() ? noted[0] : first)();
  const placeholder = answers ? "Your answer" : objects ? "Only when you object: say what to do in its place" : "A note, if you want one";
  const hint = objects ? `⌘↵: “${title(first.name)}” if the box is empty, else “Object with this text”` : `⌘↵ presses “${label(first)}”`;
  return html`<${Heading} card=${card} verb=${card.verb} />
    <${Box} card=${card} box=${box} short=${!answers} placeholder=${placeholder} busy=${busy} onSend=${keyed} />
    <div class="pf">
      <${Hint} card=${card}>${hint}<//>
      ${[...noted, ...free].map(
        (o) => html`<${SendButton} key=${o.name} class=${`mini${o === first ? " pri" : ""}`} busy=${sendingOf(card.key)?.move === o.name} action="close" word=${o.busy} disabled=${off} onClick=${choose(o)}>${label(o)}<//>`,
      )}
    </div>`;
}

const WAITS_FOR = { proposal: "your proposal", review: "your review", blocked: "your word: it is blocked" };

function Status({ card, task, box, off, busy }) {
  const move = (m) => off || !m || send(card, task, "move", box.current.value, m);
  return html`<div class="nh"><span class="chip need">${card.need}</span>This task waits for ${WAITS_FOR[card.need]}.</div>
    <${Box} card=${card} box=${box} short placeholder="A note for the move; a send-back needs one" busy=${busy} onSend=${() => move(card.moves[0])} />
    <div class="pf">
      <${Hint} card=${card}>The note goes with the move you press · ⌘↵ presses the first<//>
      ${card.moves.map(
        (m, i) => html`<${SendButton} key=${m.name} class=${`mv${i ? "" : " pri"}`} data-act="move" data-move=${m.name} title=${`Move to ${m.to}`} busy=${sendingOf(card.key)?.move === m.name} action="move" disabled=${off} onClick=${() => move(m)}>→ ${m.name}<//>`,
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
      ${session ? html`<${SendButton} class="nav" busy=${Boolean(sendingOf(focusKey(task.id, session.agent)))} action="open" onClick=${() => focusWindow(task, session)}>⧉ go to the window<//>` : null}
    </div>`;
}

const VIEWS = { question: Question, item: Item, status: Status, permission: Permission };

function Card({ card, task, now }) {
  const box = useRef(null);
  const state = states.get(card.key);
  const busy = Boolean(sendingOf(card.key));
  // After a send that the board accepted, the buttons stay disabled until the
  // board drops the need of the card.
  const off = busy || Boolean(card.gone || state?.closed) || state?.sent === true || state?.sent === task;
  const View = VIEWS[card.group];
  return html`<div class="ncard" data-card=${card.kind}>
    <${View} card=${card} task=${task} now=${now} box=${box} off=${off} busy=${busy} />
    ${state?.error ? html`<div class="pe" role="alert">${state.error}</div>` : null}
  </div>`;
}

// Cards shows the cards of task, an item of the answer of `GET /api/tasks`. A
// card whose send is on its way, or was refused, stays when the board no
// longer has its need, so that its text is not lost; a refusal is forgotten
// when the human leaves the task.
export function Cards({ task, asked, now, lost }) {
  const [, setDrawn] = useState(0);
  current = task.id;
  useEffect(() => {
    redraw = () => setDrawn((n) => n + 1);
    return () => {
      // The cards of the next task are drawn before this runs.
      if (current === task.id) current = "";
      for (const [key, state] of states) {
        if (key.split(":")[1] === task.id && !sendingOf(key)) Object.assign(state, { error: "", closed: false, missing: false });
      }
    };
  }, []);
  const held = [...states.values()].filter((s) => s.card?.task === task.id && (sendingOf(s.card.key) || (s.error && !s.missing))).map((s) => s.card);
  const cards = withHeld(cardsOf(task, now, asked, lost), held);
  if (!cards.length) return null;
  return html`<div class="d-needs">
    ${cards.map((card) => html`<${Card} key=${card.key} card=${card} task=${task} now=${now} />`)}
  </div>`;
}
