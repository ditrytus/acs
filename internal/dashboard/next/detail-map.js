// The Map tab of the detail: what the task waits for, the task, and what waits
// for it, one step on each side. A click on a card walks the chain.

import { h } from "preact";
import htm from "htm";
import { mapOf } from "./detail-state.js";
import { Mark } from "./marks.js";
import { rowView } from "./row.js";

const html = htm.bind(h);

// Card shows task as a button that walks to it, or without walk as the card of
// the open task. `more` is the line which says that the chain goes on past the
// card, or "".
function Card({ task, now, lost, more, walk }) {
  const { pill, session } = rowView(task, now, lost);
  const content = html`<span class="mc-head">
      <span class="emo">${task.emoji}</span>
      <span class="task-id">${task.id}</span>
      ${session && html`<${Mark} kind=${session.kind} label=${session.label} />`}
    </span>
    <span class="mt">${task.title}</span>
    <span class="pill ${pill}">${task.status}</span>
    ${more ? html`<span class="mx">${more}</span>` : null}`;
  const name = `mc${task.category === "done" ? " done" : ""}`;
  return walk
    ? html`<button type="button" class=${name} data-card=${task.id} title=${task.title} onClick=${(event) => walk(task.id, event.detail === 0)}>${content}</button>`
    : html`<div class="${name} self" data-card=${task.id} title=${task.title}>${content}</div>`;
}

const Column = ({ title, empty, cards }) =>
  html`<div class="mcol" role="group" aria-label=${title}>
    <h3>${title}</h3>
    ${cards.length ? cards : html`<span class="quiet">${empty}</span>`}
  </div>`;

function MapTab({ task, tasks, now, lost, walk }) {
  const { waitsFor, waiting } = mapOf(task, tasks);
  const cards = (side, more) =>
    side.map((card) => html`<${Card} key=${card.task.id} task=${card.task} now=${now} lost=${lost} more=${card.more ? more(card.more) : ""} walk=${walk} />`);
  return html`<div>
    <div class="map">
      <${Column} title="It waits for" empty="waits for nothing" cards=${cards(waitsFor, (n) => `waits for ${n} more`)} />
      <span class="marrow" aria-hidden="true">→</span>
      <${Column} title="This task" cards=${[html`<${Card} key=${task.id} task=${task} now=${now} lost=${lost} />`]} />
      <span class="marrow" aria-hidden="true">→</span>
      <${Column} title="Waits for it" empty="nothing waits for it" cards=${cards(waiting, (n) => `${n} more ${n === 1 ? "waits" : "wait"} for it`)} />
    </div>
    ${waitsFor.length || waiting.length ? html`<div class="quiet maphint">Click a task to walk the chain; the map follows.</div>` : null}
  </div>`;
}

// mapTab is the object of this tab for the tab bar.
export const mapTab = { name: "map", label: "Map", View: MapTab };
