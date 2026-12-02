// The mark of a session and the words about its last sign of life, as the rows
// and the detail draw them.

import { h } from "preact";
import htm from "htm";
import { MARKS } from "./row.js";

const html = htm.bind(h);

// Mark is the mark of a session of one kind: a key of [MARKS], or the state of
// a session that is over, "closed" or "ended".
export function Mark({ kind }) {
  return html`<span class="mk ${kind}" title=${MARKS[kind]?.title || kind}>${kind === "working" ? [html`<i />`, html`<i />`, html`<i />`] : null}</span>`;
}

// signOf returns the content of the line about the sign of life of session, a
// result of sessionLine.
export const signOf = (session) => [
  session.tool ? html`<span class="tool" title=${session.tool}>${session.tool}</span>` : null,
  session.tool ? " · " : session.before || null,
  html`<span class="age">${session.age}</span>`,
  session.after || null,
];
