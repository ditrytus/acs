// The requests of the page that have no answer yet, and the sign of one: the
// button that sent it, and the mark of a task whose button is not on the page.
// Every button that sends a request is drawn here.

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
// is not on the page.
export const unseen = (id) => [...requests.values()].some((r) => r.task === id && !r.seen());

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
// has one, and seen, which says whether its button is on the page; by default
// it is not.
export async function during(key, { task = "", action, move, seen = () => false }, send) {
  requests.set(key, { task, action, move, seen, since: Date.now() });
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
// the word of action, and takes no press.
export function SendButton({ busy, action, disabled, class: name = "", children, ...props }) {
  return html`<button type="button" ...${props} class=${busy ? `${name} busy` : name} aria-busy=${busy ? "true" : null} disabled=${busy || disabled}>
    ${busy ? html`<${Spin} />${WORDS[action]}` : children}
  </button>`;
}

// TaskSign is the mark of the task with the given id while [unseen] is true.
export const TaskSign = ({ id }) =>
  unseen(id) ? html`<span class="tsign" role="img" aria-label="An action is in progress" title="An action is in progress"><${Spin} /></span>` : null;
