// The requests of the page that have no answer yet, and the signs of one: the
// button that sends a request, and the mark of its task.

import { h } from "preact";
import htm from "htm";
import { SAY_AFTER, WORDS } from "./sending-state.js";

const html = htm.bind(h);

// How often the page draws the time of a request again, in milliseconds.
const TICK = 500;

const requests = new Map();
const listeners = new Set();
let ticker;

const changed = () => listeners.forEach((draw) => draw());

// onSending calls draw each time a request starts or ends, and while one runs.
export const onSending = (draw) => listeners.add(draw);

// sendingOf returns the request of key that runs, or undefined.
export const sendingOf = (key) => requests.get(key);

// unseen says whether a request of the task with the given id runs whose button
// the page cannot count on to be in view: see seen of [during].
const unseen = (id) => [...requests.values()].some((r) => r.task === id && !r.seen());

// readRunning asks which check or script the server runs for the move of
// request. With no answer, the request keeps what it had.
async function readRunning(request) {
  request.asking = true;
  try {
    const res = await fetch(`/api/tasks/${encodeURIComponent(request.task)}/running`);
    if (res.ok) request.running = await res.json();
  } catch (err) {
    console.error("acs dashboard: could not read what runs", err);
  }
  request.asking = false;
}

function tick() {
  for (const request of requests.values()) {
    if (request.action === "move" && !request.asking && Date.now() - request.since >= SAY_AFTER) readRunning(request);
  }
  changed();
}

// during runs send, the request of key, and returns what it returns. facts has
// the id of its task, its action (a key of [WORDS]), the name of its move if it
// has one, and seen, which says whether its button stays in view. By default it
// does not, as for the buttons that open something: those of a row hide when
// the pointer leaves, and the menu closes. The task then has its mark, also
// while such a button is in view.
export async function during(key, { task = "", action, move, word, seen = () => false }, send) {
  requests.set(key, { task, action, move, word, seen, since: Date.now() });
  ticker ||= setInterval(tick, TICK);
  changed();
  try {
    return await send();
  } finally {
    requests.delete(key);
    if (!requests.size) {
      clearInterval(ticker);
      ticker = undefined;
    }
    changed();
  }
}

// Spin is the mark of a request that runs.
export const Spin = () => html`<span class="spin" aria-hidden="true" />`;

// SendButton is a button that sends a request. While busy, it shows the mark and
// the word of action, and takes no press. It is then not disabled, so that it
// keeps the focus.
export function SendButton({ busy, action, word, disabled, onClick, class: name = "", children, ...props }) {
  return html`<button type="button" ...${props} class=${busy ? `${name} busy` : name} aria-busy=${busy ? "true" : null} aria-disabled=${busy ? "true" : null} disabled=${!busy && disabled} onClick=${busy ? undefined : onClick}>
    ${busy ? html`<${Spin} />${word || WORDS[action]}` : children}
  </button>`;
}

// TaskSign is the mark of the task with the given id while [unseen] is true.
export const TaskSign = ({ id }) =>
  unseen(id) ? html`<span class="tsign" role="img" aria-label="An action is in progress" title="An action is in progress"><${Spin} /></span>` : null;
