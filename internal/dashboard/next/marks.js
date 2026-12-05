// The mark of a session and the words about its last sign of life, as the rows
// and the detail draw them.

import { h } from "preact";
import htm from "htm";
import { MARKS } from "./row.js";

const html = htm.bind(h);

const BARS = new Set(["working", "quiet"]);

// Mark is the mark of a session of one kind: a key of [MARKS], the state of a
// session that is over, "closed" or "ended", or "none" for no session. label
// takes the place of the tooltip of the kind.
export function Mark({ kind, label }) {
  return html`<span class="mk ${kind}" title=${label || MARKS[kind]?.title || (kind === "none" ? "no session" : kind)}>${BARS.has(kind) ? [html`<i />`, html`<i />`, html`<i />`] : null}</span>`;
}

// signOf returns the content of the line about the sign of life of session, a
// result of sessionLine.
export const signOf = (session) => [
  session.tool ? html`<span class="tool" title=${[session.tool, session.title].filter(Boolean).join("\n")}>${session.tool}</span>` : null,
  session.words ? html`<span class="words">${session.words}</span>` : null,
  session.tool ? `${session.more || ""} · ` : session.before?.slice(session.words?.length || 0) || null,
  html`<span class="age">${session.age}</span>`,
  session.after || null,
];
