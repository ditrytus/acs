// The History tab of the detail: one line for each event of the task, newest
// first, under the day of the event.

import { h } from "preact";
import { useState } from "preact/hooks";
import htm from "htm";
import { historyOf, reading } from "./detail-state.js";

const html = htm.bind(h);

const dayOf = (time) => new Date(time).toLocaleDateString([], { weekday: "short", day: "numeric", month: "short", year: "numeric" });
const hourOf = (time) => new Date(time).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });

// Event is one line. The server formats it; its tooltip is the line of
// `acs show`.
const Event = ({ event }) =>
  html`<div class="hrow" data-seq=${event.sequence} data-type=${event.type.split(".")[0]}>
    <span class="ht" title=${new Date(event.time).toLocaleString()}>${hourOf(event.time)}</span>
    <span class="ha" title=${event.actor}>${event.actor}</span>
    <span class="hs" title=${event.summary} dangerouslySetInnerHTML=${{ __html: event.line_html }} />
  </div>`;

function HistoryTab({ full, failed, memory }) {
  const [all, setAll] = useState(memory.allEvents);
  const toggle = (e) => {
    memory.setAllEvents(e.currentTarget.checked);
    setAll(e.currentTarget.checked);
  };
  const waits = reading(full, failed);
  // One flat list with a key for each child, so that a new event keeps the
  // element of each line.
  let day = "";
  const lines = historyOf(full?.history, all).flatMap((event) => {
    const of = dayOf(event.time);
    const line = html`<${Event} key=${event.sequence} event=${event} />`;
    if (of === day) return [line];
    day = of;
    return [html`<div key=${`day:${of}`} class="hday">${of}</div>`, line];
  });
  return html`<div>
    <label class="hbar"><input type="checkbox" checked=${all} onChange=${toggle} /> sessions, checks and actions</label>
    ${waits ? html`<div class="quiet d-empty">${waits}</div>` : null}
    ${lines}
  </div>`;
}

// historyTab is the object of this tab for the tab bar.
export const historyTab = { name: "history", label: "History", View: HistoryTab };
